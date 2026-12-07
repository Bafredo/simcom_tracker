import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  Activity,
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  Battery,
  Check,
  ChevronRight,
  Clock,
  Copy,
  KeyRound,
  Laptop,
  LayoutDashboard,
  LogOut,
  MapPin,
  Plus,
  RefreshCw,
  Search,
  Settings,
  ShieldCheck,
  Signal,
  Trash2,
  Users,
  X,
} from "lucide-react";
import { api } from "./api";
import { useWorkspaceRoute } from "./useWorkspaceRoute";
import DeviceControls from "./components/DeviceControls";
import AuditLog from "./components/AuditLog";
import { applyEvent, isOnline, locationOf, seenAt } from "./device";
import AuthPage from "./components/AuthPage";
import Modal from "./components/Modal";
import History from "./components/History";
import DeviceTable from "./components/DeviceTable";
import { DeviceForm, UserForm } from "./components/Forms";
import { Brand, MapView, Empty } from "./components/shared";
const navItems = [
  { id: "overview", label: "Overview", icon: LayoutDashboard },
  { id: "devices", label: "Devices", icon: Laptop },
  { id: "map", label: "Live map", icon: MapPin },
  { id: "history", label: "Location history", icon: Clock },
  { id: "settings", label: "Account & security", icon: Settings },
];
export default function App() {
  const [user, setUser] = useState(null);
  const [booting, setBooting] = useState(true);
  const {
    tab: requestedTab,
    setTab,
    selectedId,
    setSelectedId,
    navigate,
  } = useWorkspaceRoute();
  const [devices, setDevices] = useState([]);
  const [users, setUsers] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [connected, setConnected] = useState(false);
  const [search, setSearch] = useState("");
  const [modal, setModal] = useState(null);
  const [result, setResult] = useState(null);
  const [sessions, setSessions] = useState([]);
  const [notice, setNotice] = useState("");
  const [now, setNow] = useState(() => Date.now());
  const generation = useRef(0);
  const admin = user?.role === "admin";
  const tab =
    !admin && ["users", "audit"].includes(requestedTab)
      ? "overview"
      : requestedTab;
  const selected = devices.find((d) => d.id === selectedId) || devices[0];
  const reset = useCallback(() => {
    generation.current++;
    setUser(null);
    setDevices([]);
    setUsers([]);
    setSessions([]);
    navigate({ tab: "overview", selectedId: "" }, true);
    setModal(null);
    setResult(null);
    setNotice("");
    setError("");
    setSearch("");
    setLoading(false);
    setConnected(false);
  }, [navigate]);
  const onSession = useCallback((data) => {
    setUser(data.user);
    setBooting(false);
  }, []);
  useEffect(() => {
    let active = true;
    api.bootstrap().then((data) => {
      if (active) {
        if (data) setUser(data.user);
        setBooting(false);
      }
    });
    window.addEventListener("session-expired", reset);
    return () => {
      active = false;
      window.removeEventListener("session-expired", reset);
    };
  }, [reset]);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 30000);
    return () => clearInterval(timer);
  }, []);
  const load = useCallback(async () => {
    const id = ++generation.current;
    setLoading(true);
    setError("");
    try {
      const [list, directory] = await Promise.all([
        api.getDevices(admin),
        admin ? api.getUsers() : Promise.resolve(null),
      ]);
      if (id !== generation.current) return;
      setDevices(list || []);
      if (admin) {
        setUsers(directory || []);
      }
    } catch (e) {
      if (id === generation.current) setError(e.message);
    } finally {
      if (id === generation.current) setLoading(false);
    }
  }, [admin]);
  useEffect(() => {
    let cancelled = false;
    queueMicrotask(() => {
      if (user && !cancelled) load();
    });
    return () => {
      cancelled = true;
    };
  }, [user, load]);
  useEffect(() => {
    if (!user) return;
    const ws = api.connectWebSocket((event) => {
      if (
        event.type === "CONNECTED" ||
        event.type === "OWNERSHIP_CHANGED" ||
        event.type === "DEVICE_UPDATED" ||
        event.type === "COMMAND_UPDATE"
      )
        load();
      else setDevices((old) => applyEvent(old, event));
    }, setConnected);
    return () => ws.close();
  }, [user, load]);
  useEffect(() => {
    if (tab === "settings" && user)
      api
        .sessions()
        .then(setSessions)
        .catch((e) => setError(e.message));
  }, [tab, user]);
  const closeModal = useCallback(() => setModal(null), []);
  const act = async (fn, message) => {
    setError("");
    try {
      await fn();
      setNotice(message);
      await load();
    } catch (e) {
      setError(e.message);
    }
  };
  if (booting)
    return (
      <div className="boot-screen">
        <Brand />
        <p>Opening your workspace…</p>
      </div>
    );
  if (!user) return <AuthPage onSession={onSession} />;
  const visible = devices.filter((d) =>
    `${d.name} ${d.deviceUuid} ${d.assetTag}`
      .toLowerCase()
      .includes(search.toLowerCase()),
  );
  const online = devices.filter((d) => isOnline(d, now)).length;
  const own = devices.filter((d) => d.ownerId === user.id).length;
  const title = {
    overview: admin ? "Fleet overview" : "Your connected world",
    devices: admin ? "Device inventory" : "Your devices",
    map: "A little closer, in real time",
    history: "Every journey has a story",
    users: "People & assignments",
    settings: "Your account, protected",
    audit: "Activity & operations",
  }[tab];
  const submitModal = async (data) => {
    let response;
    let message = "Operation completed successfully.";
    if (modal.mode === "pair")
      response = await api.bindDevice(data.identifier, data.secret);
    if (modal.mode === "claim") response = await api.claimDevice(data.token);
    if (modal.mode === "edit") {
      if (admin) {
        response = await api.adminUpdateDevice(modal.device.id, data);
      } else {
        response = await api.updateDevice(modal.device.id, data);
      }
      message = "Device updated successfully.";
    }
    if (modal.mode === "enroll") {
      response = await api.enrollDevice(data);
      message = "Tracker successfully enrolled into inventory.";
    }
    if (modal.mode === "assign") {
      response = await api.assignDevice(modal.device.id, data.userId);
      message = "Device assigned to user.";
    }
    if (modal.mode === "createUser") {
      response = await api.adminCreateUser(data);
      message = `User account for ${response.fullName} created.`;
    }
    if (modal.mode === "editUser") {
      response = await api.adminUpdateUser(modal.targetUser.id, data);
      message = `User ${response.fullName} updated.`;
    }
    if (modal.mode === "resetUserPassword") {
      response = await api.adminResetPassword(
        modal.targetUser.id,
        data.password,
      );
      message = "User password updated. Active sessions revoked.";
    }
    setModal(null);
    if (response?.pairingCode || response?.secret) setResult(response);
    setNotice(message);
    await load();
  };
  const details = selected && (
    <div className="panel detail-panel">
      <div className="detail-top">
        <span className="device-glyph">
          <Laptop size={27} />
        </span>
        <span className={`status ${isOnline(selected, now) ? "online" : ""}`}>
          <i />
          {isOnline(selected, now) ? "Online" : "Offline"}
        </span>
      </div>
      <span className="eyebrow">{selected.assetTag || "CONNECTED DEVICE"}</span>
      <h2>{selected.name}</h2>
      <p className="muted">{selected.laptopModel || selected.deviceUuid}</p>
      <div className="device-metrics">
        <div>
          <Battery size={18} />
          <strong>
            {selected.battery ?? locationOf(selected)?.battery ?? "—"}
            {(selected.battery ?? locationOf(selected)?.battery) != null
              ? "%"
              : ""}
          </strong>
          <span>Battery</span>
        </div>
        <div>
          <Signal size={18} />
          <strong>
            {selected.signal ?? locationOf(selected)?.signal ?? "—"}
          </strong>
          <span>Signal · dBm</span>
        </div>
        <div>
          <Activity size={18} />
          <strong>{locationOf(selected)?.speed?.toFixed(1) ?? "—"}</strong>
          <span>Speed · km/h</span>
        </div>
      </div>
      <div className="detail-row">
        <Clock size={15} />
        <div>
          <small>LAST SIGNAL</small>
          <span>{seenAt(selected)}</span>
        </div>
      </div>
      <div className="detail-row">
        <MapPin size={15} />
        <div>
          <small>LAST KNOWN POSITION</small>
          <span>
            {locationOf(selected)
              ? `${selected.latestLocation.latitude.toFixed(5)}, ${selected.latestLocation.longitude.toFixed(5)}`
              : "Waiting for a GPS fix"}
          </span>
        </div>
      </div>
      <div className="detail-row">
        <ShieldCheck size={15} />
        <div>
          <small>ASSET STATUS</small>
          <span>{selected.status.replaceAll("_", " ")}</span>
        </div>
      </div>
      <button className="secondary full" onClick={() => setTab("history")}>
        Explore location history <ArrowUpRight size={16} />
      </button>
      <DeviceControls key={selected.id} device={selected} onChanged={load} />
      <div className="detail-actions">
        <button
          className="text-button"
          onClick={() => setModal({ mode: "edit", device: selected })}
        >
          Edit details
        </button>
        {selected.ownerId && (
          <button
            className="text-button"
            onClick={async () => {
              try {
                setResult(await api.transferDevice(selected.id));
              } catch (e) {
                setError(e.message);
              }
            }}
          >
            Transfer device
          </button>
        )}
      </div>
    </div>
  );
  return (
    <div className="workspace">
      <a className="skip-link" href="#workspace-main">
        Skip to content
      </a>
      <aside className="sidebar">
        <Brand />
        <div className="workspace-label">
          {admin ? "ADMIN WORKSPACE" : "PERSONAL WORKSPACE"}
        </div>
        <nav>
          {[
            ...navItems,
            ...(admin ? [{ id: "users", label: "People", icon: Users }] : []),
          ].map((item) => (
            <button
              key={item.id}
              className={
                tab === item.id || (tab === "audit" && item.id === "settings")
                  ? "active"
                  : ""
              }
              aria-current={
                tab === item.id || (tab === "audit" && item.id === "settings")
                  ? "page"
                  : undefined
              }
              title={item.label}
              onClick={() => setTab(item.id)}
            >
              <item.icon size={19} />
              <span className="nav-label">{item.label}</span>
              {tab === item.id && <span className="nav-dot" />}
            </button>
          ))}
        </nav>
        <div className="sidebar-help">
          <ShieldCheck size={22} />
          <strong>Private by design</strong>
          <p>Your devices, visible only to authorized accounts.</p>
        </div>
        <div className="profile">
          <span className="avatar">
            {user.fullName?.charAt(0).toUpperCase()}
          </span>
          <div>
            <strong>{user.fullName}</strong>
            <small>{admin ? "Administrator" : "Personal account"}</small>
          </div>
          <button
            className="icon-button"
            aria-label="Sign out"
            onClick={() => api.logout().catch(() => {})}
          >
            <LogOut size={17} />
          </button>
        </div>
      </aside>
      <main className="main-content" id="workspace-main">
        <header className="topbar">
          <span className="breadcrumb">
            Workspace <ChevronRight size={13} />{" "}
            {navItems.find((n) => n.id === tab)?.label || "People"}
          </span>
          <div>
            <span className={`live-indicator ${connected ? "connected" : ""}`}>
              <i />
              {connected ? "Live connection" : "Live updates unavailable"}
            </span>
            <button
              className="icon-button"
              aria-label="Refresh devices"
              disabled={loading}
              onClick={load}
            >
              <RefreshCw size={17} className={loading ? "spinning" : ""} />
            </button>
          </div>
        </header>
        <div className="page-heading">
          <div>
            <span className="eyebrow">
              {new Date(now).toLocaleDateString(undefined, {
                weekday: "long",
                month: "long",
                day: "numeric",
              })}
            </span>
            <h1>{title}</h1>
            <p>
              {admin
                ? "One clear view of your fleet, its people, and its journey."
                : `Welcome back, ${user.fullName?.split(" ")[0]}. Everything you care about, in view.`}
            </p>
          </div>
          <button
            className="primary"
            onClick={() =>
              tab === "audit"
                ? setTab("settings")
                : setModal({
                    mode: admin
                      ? tab === "users"
                        ? "createUser"
                        : "enroll"
                      : "pair",
                  })
            }
          >
            <Plus size={17} />
            {tab === "audit"
              ? "Back to account"
              : admin
                ? tab === "users"
                  ? "Add user"
                  : "Enroll device"
                : "Connect a device"}
          </button>
        </div>
        {error && (
          <div className="notice error" role="alert">
            {error}
            <button className="text-button" onClick={load}>
              Try again
            </button>
          </div>
        )}
        {notice && (
          <div className="notice success" role="status">
            <Check size={16} />
            {notice}
            <button
              className="icon-button"
              aria-label="Dismiss notification"
              onClick={() => setNotice("")}
            >
              <X size={15} />
            </button>
          </div>
        )}
        {tab === "overview" && (
          <>
            <div className="stats-grid">
              {[
                {
                  icon: Laptop,
                  label: admin ? "Registered devices" : "Your devices",
                  value: devices.length,
                  detail: admin
                    ? `${own} assigned to you`
                    : "Connected to your account",
                },
                {
                  icon: Signal,
                  label: "Online now",
                  value: online,
                  detail: "Signal received in the last 3 minutes",
                },
                {
                  icon: MapPin,
                  label: "Located devices",
                  value: devices.filter(locationOf).length,
                  detail: "With a recorded GPS position",
                },
              ].map((stat) => (
                <div className="panel stat" key={stat.label}>
                  <div>
                    <span>{stat.label}</span>
                    <stat.icon size={19} />
                  </div>
                  <strong>{stat.value.toString().padStart(2, "0")}</strong>
                  <small>{stat.detail}</small>
                </div>
              ))}
            </div>
            {devices.length ? (
              <>
                <div className="section-heading">
                  <h2>
                    {admin ? "Your fleet, on the map" : "Where things stand"}
                  </h2>
                  <button className="text-button" onClick={() => setTab("map")}>
                    Open live map <ArrowUpRight size={15} />
                  </button>
                </div>
                <div className="overview-grid">
                  <div className="panel map-panel">
                    <MapView
                      devices={devices}
                      selectedDevice={selected}
                      onSelectDevice={(d) => setSelectedId(d.id)}
                    />
                    <div className="map-caption">
                      <span className="status online">
                        <i /> LIVE SIGNALS · LAST KNOWN POSITIONS
                      </span>
                      <span>
                        {devices.filter(locationOf).length} devices located
                      </span>
                    </div>
                  </div>
                  {details}
                </div>
                <div className="section-heading">
                  <h2>{admin ? "Inventory at a glance" : "Your devices"}</h2>
                  <button
                    className="text-button"
                    onClick={() => setTab("devices")}
                  >
                    View all <ArrowRight size={15} />
                  </button>
                </div>
                <DeviceTable
                  devices={devices.slice(0, 5)}
                  admin={admin}
                  onSelect={(d) => {
                    setSelectedId(d.id);
                    setTab("map");
                  }}
                />
              </>
            ) : (
              <Empty
                title={
                  loading
                    ? "Loading your devices…"
                    : error
                      ? "Devices could not be loaded"
                      : "Your first connection starts here"
                }
                text={
                  error
                    ? "Check your connection and try refreshing."
                    : "Connect a tracker with its pairing code to see its location and journey."
                }
                action={
                  !loading &&
                  !error && (
                    <button
                      className="primary"
                      onClick={() =>
                        setModal({ mode: admin ? "enroll" : "pair" })
                      }
                    >
                      <Plus size={16} />
                      {admin
                        ? "Enroll your first device"
                        : "Connect your first device"}
                    </button>
                  )
                }
              />
            )}
          </>
        )}
        {tab === "devices" && (
          <>
            <div className="section-heading">
              <div className="search-box">
                <Search size={17} />
                <input
                  aria-label="Search devices"
                  placeholder="Search name, identifier, or asset tag…"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>
              <button
                className="secondary"
                onClick={() => setModal({ mode: "claim" })}
              >
                <ArrowDownLeft size={16} />
                Accept a transfer
              </button>
            </div>
            <DeviceTable
              devices={visible}
              admin={admin}
              onSelect={(d) => {
                setSelectedId(d.id);
                setTab("map");
              }}
              actions={(d) => (
                <>
                  <button
                    className="text-button"
                    onClick={() => setModal({ mode: "edit", device: d })}
                  >
                    Edit
                  </button>
                  {admin && (
                    <button
                      className="text-button"
                      onClick={() => setModal({ mode: "assign", device: d })}
                    >
                      Assign
                    </button>
                  )}
                  {admin && !d.ownerId && (
                    <button
                      className="text-button"
                      onClick={async () => {
                        try {
                          setResult(await api.pairingCode(d.id));
                        } catch (e) {
                          setError(e.message);
                        }
                      }}
                    >
                      Pairing code
                    </button>
                  )}
                  {admin && (
                    <button
                      className="text-button danger"
                      title="Purge GPS history"
                      onClick={() =>
                        setModal({ mode: "purgeHistory", device: d })
                      }
                    >
                      Purge
                    </button>
                  )}
                  {d.ownerId && (
                    <button
                      className="text-button danger"
                      onClick={() => setModal({ mode: "remove", device: d })}
                    >
                      Remove
                    </button>
                  )}
                  {admin && (
                    <button
                      className="icon-button danger"
                      aria-label={`Delete ${d.name}`}
                      onClick={() => setModal({ mode: "delete", device: d })}
                    >
                      <Trash2 size={15} />
                    </button>
                  )}
                </>
              )}
            />
          </>
        )}
        {tab === "map" && (
          <div className="overview-grid">
            <div className="panel map-panel full-map">
              <MapView
                devices={devices}
                selectedDevice={selected}
                onSelectDevice={(d) => setSelectedId(d.id)}
              />
            </div>
            {details || (
              <Empty
                title="Nothing on the map yet"
                text="Connect your tracker to get started."
              />
            )}
          </div>
        )}
        {tab === "history" && (
          <>
            <label className="device-selector">
              Device
              <select
                value={selected?.id || ""}
                onChange={(e) => setSelectedId(e.target.value)}
              >
                {devices.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.name}
                  </option>
                ))}
              </select>
            </label>
            <History key={selected?.id || "none"} device={selected} />
          </>
        )}
        {tab === "users" && admin && (
          <div className="panel table-wrap responsive-table">
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                marginBottom: 16,
                flexWrap: "wrap",
                gap: 12,
              }}
            >
              <div>
                <h2>User Management</h2>
                <p className="muted" style={{ margin: 0 }}>
                  Manage account roles, credentials, and access permissions
                  across the platform.
                </p>
              </div>
            </div>
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Email</th>
                  <th>Phone</th>
                  <th>Role</th>
                  <th>Assigned devices</th>
                  <th>Actions</th>
                </tr>
              </thead>
              <tbody>
                {users.map((u) => (
                  <tr key={u.id}>
                    <td data-label="Name">
                      <strong>{u.fullName}</strong>
                    </td>
                    <td data-label="Email">{u.email}</td>
                    <td data-label="Phone">{u.phoneNumber || "—"}</td>
                    <td data-label="Role">
                      <span
                        className={`status ${u.role === "admin" ? "online" : ""}`}
                      >
                        {u.role}
                      </span>
                    </td>
                    <td data-label="Assigned devices">
                      {devices.filter((d) => d.ownerId === u.id).length}
                    </td>
                    <td data-label="Actions">
                      <div
                        style={{
                          display: "flex",
                          gap: 6,
                          alignItems: "center",
                          flexWrap: "wrap",
                        }}
                      >
                        <button
                          className="text-button"
                          onClick={() =>
                            setModal({ mode: "editUser", targetUser: u })
                          }
                        >
                          Edit
                        </button>
                        <button
                          className="text-button"
                          onClick={() =>
                            setModal({
                              mode: "resetUserPassword",
                              targetUser: u,
                            })
                          }
                        >
                          Password
                        </button>
                        <button
                          className="text-button"
                          title="Terminate all active logins"
                          onClick={() =>
                            act(
                              () => api.adminRevokeUserSessions(u.id),
                              `Sessions revoked for ${u.fullName}.`,
                            )
                          }
                        >
                          Revoke sessions
                        </button>
                        {u.id !== user.id && (
                          <button
                            className="icon-button danger"
                            title={`Delete ${u.fullName}`}
                            onClick={() =>
                              setModal({ mode: "deleteUser", targetUser: u })
                            }
                          >
                            <Trash2 size={15} />
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {tab === "audit" && admin && <AuditLog />}
        {tab === "settings" && (
          <div className="settings-grid">
            <div className="panel settings-panel">
              <span className="eyebrow">YOUR PROFILE</span>
              <h2>{user.fullName}</h2>
              <p className="muted">{user.email}</p>
              <div className="account-role">
                <ShieldCheck size={18} />
                {admin ? "Administrator account" : "Personal account"}
              </div>
              <p className="muted">
                Web and mobile can stay signed in together. Revoke a session to
                remove its access immediately.
              </p>
              <button
                className="secondary"
                onClick={() => setModal({ mode: "claim" })}
              >
                <KeyRound size={16} />
                Accept a device transfer
              </button>
            </div>
            <div className="panel settings-panel">
              <h2>Active sessions</h2>
              <p className="muted">
                Manage the devices signed into your account.
              </p>
              <button
                className="secondary full"
                onClick={() => api.logout().catch(() => {})}
              >
                <LogOut size={17} />
                Sign out
              </button>
              {admin && (
                <button className="text-button" onClick={() => setTab("audit")}>
                  View activity & operations
                </button>
              )}
              {sessions.length === 0 && (
                <p className="muted">
                  No sessions loaded. Refresh to try again.
                </p>
              )}
              {sessions.map((session) => (
                <div className="session-row" key={session.id}>
                  <Laptop size={18} />
                  <div>
                    <strong>
                      {session.deviceName || "Connected device"}
                      {session.current ? " · This session" : ""}
                    </strong>
                    <small>
                      {new Date(session.createdAt).toLocaleString()}
                    </small>
                  </div>
                  <button
                    className="text-button danger"
                    onClick={async () => {
                      try {
                        await api.revokeSession(session.id);
                        setSessions(await api.sessions());
                      } catch (e) {
                        setError(e.message);
                      }
                    }}
                  >
                    Revoke
                  </button>
                </div>
              ))}
            </div>
          </div>
        )}
        <footer className="workspace-footer">
          <span>SIMCOMTRACK · A clearer connection.</span>
          <span>
            <ShieldCheck size={13} /> Private device tracking
          </span>
        </footer>
      </main>
      {modal && (
        <Modal
          title={
            {
              pair: "Connect your device",
              claim: "Accept a device transfer",
              enroll: "Enroll a tracker",
              edit: "Edit device details",
              assign: "Assign a device",
              remove: "Remove device from account?",
              delete: "Delete this tracker?",
              purgeHistory: "Purge location history?",
              createUser: "Add new user",
              editUser: `Edit ${modal.targetUser?.fullName || "user"}`,
              resetUserPassword: `Reset password for ${modal.targetUser?.fullName || "user"}`,
              deleteUser: `Delete ${modal.targetUser?.fullName || "user"}?`,
            }[modal.mode]
          }
          onClose={closeModal}
        >
          {["remove", "delete"].includes(modal.mode) ? (
            <>
              <p className="muted">
                {modal.mode === "delete"
                  ? "This permanently deletes the inventory record and its location history."
                  : "This removes account ownership and cancels pending transfers. An administrator must issue a new pairing code before it can be claimed again."}
              </p>
              <button
                className="primary danger-button"
                onClick={() => {
                  const d = modal.device;
                  const deleting = modal.mode === "delete";
                  setModal(null);
                  act(
                    () =>
                      deleting
                        ? api.deleteDevice(d.id)
                        : api.releaseDevice(d.id),
                    deleting
                      ? "Device deleted."
                      : "Device removed from account.",
                  );
                }}
              >
                Confirm {modal.mode === "delete" ? "deletion" : "removal"}
              </button>
            </>
          ) : modal.mode === "deleteUser" ? (
            <>
              <p className="muted">
                Are you sure you want to permanently delete{" "}
                <strong>{modal.targetUser?.fullName}</strong>? Any devices
                assigned to this user will be unassigned and returned to the
                inventory pool, and all active sessions will be terminated.
              </p>
              <button
                className="primary danger-button"
                onClick={() => {
                  const u = modal.targetUser;
                  setModal(null);
                  act(
                    () => api.adminDeleteUser(u.id),
                    `User ${u.fullName} deleted successfully.`,
                  );
                }}
              >
                Confirm user deletion
              </button>
            </>
          ) : modal.mode === "purgeHistory" ? (
            <>
              <p className="muted">
                Are you sure you want to permanently delete all GPS history and
                route tracking records for <strong>{modal.device?.name}</strong>
                ? This action cannot be undone.
              </p>
              <button
                className="primary danger-button"
                onClick={() => {
                  const d = modal.device;
                  setModal(null);
                  act(
                    () => api.adminPurgeHistory(d.id),
                    `Location history for ${d.name} purged.`,
                  );
                }}
              >
                Confirm history purge
              </button>
            </>
          ) : ["createUser", "editUser", "resetUserPassword"].includes(
              modal.mode,
            ) ? (
            <UserForm
              mode={modal.mode}
              targetUser={modal.targetUser}
              onSubmit={submitModal}
            />
          ) : (
            <DeviceForm
              mode={modal.mode}
              device={modal.device}
              users={users}
              admin={admin}
              onSubmit={submitModal}
            />
          )}
        </Modal>
      )}
      {result && (
        <Modal
          title={
            result.token ? "Transfer ownership" : "Device connection details"
          }
          onClose={() => setResult(null)}
        >
          <p className="muted">
            {result.token
              ? "Share this single-use code with the next owner. It expires in 15 minutes."
              : "Save these details now. The telemetry key provisions your hardware; the separate pairing code connects an account."}
          </p>
          {[
            ["Transfer code", result.token],
            ["Pairing code", result.pairingCode],
            ["Hardware telemetry key", result.secret],
          ]
            .filter(([, value]) => value)
            .map(([label, value]) => (
              <div className="credential" key={label}>
                <small>{label}</small>
                <code>{value}</code>
                <button
                  className="secondary"
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(value);
                      setNotice("Code copied.");
                    } catch {
                      setNotice("Select the code to copy it manually.");
                    }
                  }}
                >
                  <Copy size={14} />
                  Copy
                </button>
              </div>
            ))}
          {result.token && (
            <button
              className="text-button danger"
              onClick={() => {
                const id = result.deviceId;
                setResult(null);
                act(() => api.cancelTransfer(id), "Transfer cancelled.");
              }}
            >
              Cancel this transfer
            </button>
          )}
        </Modal>
      )}
    </div>
  );
}
