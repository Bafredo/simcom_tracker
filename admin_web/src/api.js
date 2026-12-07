export function getBasePrefix() {
  if (typeof window === "undefined") return "";
  const path = window.location.pathname;
  if (path.startsWith("/track/") || path === "/track") {
    return "/track";
  }
  return "";
}

const API_BASE = import.meta.env?.VITE_API_BASE || `${getBasePrefix()}/api/v1`;
let token = "";
let user = null;
let refreshPromise = null;
let sessionEpoch = 0;
let sessionId = null;
let refreshAbort = null;
// Remove credentials persisted by earlier versions. Access tokens now live only in memory.
localStorage.removeItem("simcomtrack_admin_token");
localStorage.removeItem("simcomtrack_admin_user");
export const getToken = () => token;
export const getStoredUser = () => user;
function applySession(data) {
  if (data.token) {
    const next = data.sessionId || data.user?.id;
    if (next !== sessionId) {
      sessionEpoch++;
      sessionId = next;
      refreshPromise = null;
      refreshAbort?.abort();
      refreshAbort = null;
    }
    token = data.token;
    user = data.user;
  }
  return data;
}
function clearSession() {
  sessionEpoch++;
  sessionId = null;
  refreshPromise = null;
  refreshAbort?.abort();
  refreshAbort = null;
  token = "";
  user = null;
  window.dispatchEvent(new Event("session-expired"));
}
async function send(endpoint, options = {}) {
  return fetch(`${API_BASE}${endpoint}`, {
    ...options,
    credentials: "include",
    signal: options.signal || AbortSignal.timeout(15000),
    headers: {
      "Content-Type": "application/json",
      "X-Simcomtrack-Client": "web",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...options.headers,
    },
  });
}
async function decode(response) {
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(
      typeof data.error === "string"
        ? data.error
        : data.error?.message || data.message || "Request failed",
    );
    error.status = response.status;
    error.data = data;
    throw error;
  }
  return data;
}
async function refresh() {
  if (refreshPromise) return refreshPromise;
  const epoch = sessionEpoch;
  const controller = new AbortController();
  refreshAbort = controller;
  const execute = () =>
    send("/auth/refresh", {
      method: "POST",
      body: "{}",
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(15000)]),
    })
      .then(decode)
      .then((data) => {
        if (
          epoch !== sessionEpoch ||
          (sessionId && data.sessionId && sessionId !== data.sessionId)
        )
          throw new Error("Session changed");
        return applySession(data);
      });
  // Tabs share the HttpOnly cookie; serialize rotations across the origin when available.
  const running = navigator.locks?.request
    ? navigator.locks.request(
        "simcomtrack-refresh",
        { signal: controller.signal },
        execute,
      )
    : execute();
  const operation = running.finally(() => {
    if (refreshPromise === operation) refreshPromise = null;
    if (refreshAbort === controller) refreshAbort = null;
  });
  refreshPromise = operation;
  return operation;
}
async function request(endpoint, options = {}) {
  const epoch = sessionEpoch;
  const assertSession = () => {
    if (epoch !== sessionEpoch) throw new Error("Session changed");
  };
  let response = await send(endpoint, options);
  assertSession();
  if (
    response.status === 401 &&
    token &&
    !endpoint.startsWith("/auth/login") &&
    endpoint !== "/auth/google"
  ) {
    try {
      await refresh();
      assertSession();
      response = await send(endpoint, options);
      assertSession();
    } catch {
      assertSession();
      clearSession();
      throw new Error("Your session expired. Please sign in again.");
    }
  }
  if (response.status === 401 && token) clearSession();
  const data = await decode(response);
  assertSession();
  return data;
}

const post = (path, data = {}) =>
  request(path, { method: "POST", body: JSON.stringify(data) });
export const api = {
  activate: (data) => post("/auth/activate", data),
  resendActivation: (email) => post("/auth/resend-activation", { email }),
  bootstrap: () => refresh().catch(() => null),
  login: (email, password) =>
    post("/auth/login", {
      email,
      password,
      deviceName: navigator.userAgent.slice(0, 100),
      platform: "web",
    }).then(applySession),
  register: (data) =>
    post("/auth/register", { ...data, platform: "web" }).then(applySession),
  google: (idToken) =>
    post("/auth/google", {
      idToken,
      platform: "web",
      deviceName: "Browser",
    }).then(applySession),
  verifyMfa: (preAuthToken, otpCode) =>
    post("/auth/mfa/verify", {
      preAuthToken,
      otpCode,
      platform: "web",
      trustDevice: false,
      deviceName: "Browser",
    }).then(applySession),
  resendMfa: (preAuthToken) => post("/auth/mfa/resend", { preAuthToken }),
  forgot: (identifier) => post("/auth/password/forgot", { identifier }),
  reset: (data) => post("/auth/password/reset", data),
  getMe: () => request("/auth/me"),
  async logout() {
    const epoch = sessionEpoch;
    try {
      await post("/auth/logout");
    } finally {
      if (epoch === sessionEpoch) clearSession();
    }
  },
  getDevices: (admin = false) =>
    request(admin ? "/admin/devices" : "/trackers?all=false"),
  getUsers: () => request("/users"),
  adminCreateUser: (data) => post("/admin/users", data),
  adminUpdateUser: (id, data) =>
    request(`/admin/users/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),
  adminResetPassword: (id, password) =>
    post(`/admin/users/${id}/password`, { password }),
  adminDeleteUser: (id) => request(`/admin/users/${id}`, { method: "DELETE" }),
  adminRevokeUserSessions: (id) => post(`/admin/users/${id}/sessions/revoke`),
  enrollDevice: (data) => post("/admin/devices", data),
  assignDevice: (id, userId) => post(`/admin/devices/${id}/assign`, { userId }),
  unassignDevice: (id) => post(`/admin/devices/${id}/unassign`),
  pairingCode: (id) => post(`/admin/devices/${id}/pairing`),
  adminUpdateDevice: (id, data) =>
    request(`/admin/devices/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),
  adminLockDevice: (id, locked) =>
    post(`/admin/devices/${id}/lock`, { locked }),
  adminPurgeHistory: (id) =>
    request(`/admin/devices/${id}/history`, { method: "DELETE" }),
  bindDevice: (identifier, secret) =>
    post("/trackers/bind", { identifier, secret }),
  claimDevice: (transferToken) =>
    post("/trackers/claim", { token: transferToken }),
  updateDevice: (id, data) =>
    request(`/trackers/${id}`, { method: "PUT", body: JSON.stringify(data) }),
  deleteDevice: (id) => request(`/admin/devices/${id}`, { method: "DELETE" }),
  releaseDevice: (id) => post(`/trackers/${id}/release`),
  transferDevice: (id) => post(`/trackers/${id}/transfer`),
  cancelTransfer: (id) =>
    request(`/trackers/${id}/transfer`, { method: "DELETE" }),
  getHistory: (id, from, to, cursor = "") =>
    request(
      `/trackers/${id}/history?${new URLSearchParams({ from, to, ...(cursor ? { cursor } : {}), limit: "1000" })}`,
    ),
  getCommands: (id) => request(`/trackers/${id}/commands`),
  requestLock: (id, locked) => post(`/trackers/${id}/commands`, { locked }),
  audit: (before = "") =>
    request(
      `/admin/audit${before ? `?before=${encodeURIComponent(before)}` : ""}`,
    ),
  metrics: () => request("/admin/metrics"),
  sessions: () => request("/auth/sessions"),
  revokeSession: (id) => request(`/auth/sessions/${id}`, { method: "DELETE" }),
  connectWebSocket(onMessage, onStatus) {
    let socket,
      timer,
      closed = false,
      attempts = 0;
    async function connect() {
      if (closed) return;
      try {
        const { ticket } = await post("/auth/ws-ticket");
        if (closed) return;
        const wsPath = import.meta.env?.VITE_WS_BASE || `${getBasePrefix()}/ws`;
        const url = new URL(wsPath, location.href);
        url.protocol = ["https:", "wss:"].includes(url.protocol)
          ? "wss:"
          : "ws:";
        url.searchParams.set("ticket", ticket);
        socket = new WebSocket(url);
        socket.onopen = () => {
          attempts = 0;
          onStatus(true);
          onMessage({ type: "CONNECTED" });
        };
        socket.onmessage = (event) => {
          try {
            onMessage(JSON.parse(event.data));
          } catch {
            /* malformed event ignored */
          }
        };
        socket.onclose = reconnect;
        socket.onerror = () => socket.close();
      } catch {
        reconnect();
      }
    }
    function reconnect() {
      onStatus(false);
      if (!closed && token)
        timer = setTimeout(
          connect,
          Math.min(30000, 1000 * 2 ** Math.min(attempts++, 5)) +
            Math.random() * 500,
        );
    }
    connect();
    return {
      close() {
        closed = true;
        clearTimeout(timer);
        socket?.close();
      },
    };
  },
};
