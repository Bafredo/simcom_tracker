import { useCallback, useEffect, useState } from "react";
const views = new Set([
  "overview",
  "devices",
  "map",
  "history",
  "settings",
  "users",
  "audit",
]);
function readRoute() {
  const query = new URLSearchParams(location.search);
  return {
    tab: views.has(query.get("view")) ? query.get("view") : "overview",
    selectedId: query.get("device") || "",
  };
}
export function useWorkspaceRoute() {
  const [route, setRoute] = useState(readRoute);
  useEffect(() => {
    const pop = () => setRoute(readRoute());
    window.addEventListener("popstate", pop);
    return () => window.removeEventListener("popstate", pop);
  }, []);
  const navigate = useCallback((patch, replace = false) => {
    const url = new URL(location.href);
    const current = readRoute();
    const next = { ...current, ...patch };
    if (next.tab === "overview") url.searchParams.delete("view");
    else url.searchParams.set("view", next.tab);
    if (next.selectedId) url.searchParams.set("device", next.selectedId);
    else url.searchParams.delete("device");
    if (url.href !== location.href)
      window.history[replace ? "replaceState" : "pushState"]({}, "", url);
    setRoute(next);
  }, []);
  const setTab = useCallback((tab) => navigate({ tab }), [navigate]);
  const setSelectedId = useCallback(
    (selectedId) => navigate({ selectedId }),
    [navigate],
  );
  return { ...route, setTab, setSelectedId, navigate };
}
