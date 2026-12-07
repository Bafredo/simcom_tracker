import { useCallback, useEffect, useState } from "react";
import { api } from "../api";
import { Empty } from "./shared";
export default function AuditLog() {
  const [events, setEvents] = useState([]),
    [metrics, setMetrics] = useState(null),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [more, setMore] = useState(false);
  const load = useCallback(async (before = "") => {
    setBusy(true);
    setError("");
    try {
      const [rows, health] = await Promise.all([
        api.audit(before),
        api.metrics(),
      ]);
      setEvents((old) => (before ? [...old, ...rows] : rows));
      setMore(rows.length === 100);
      setMetrics(health);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }, []);
  useEffect(() => {
    let cancelled = false;
    queueMicrotask(() => {
      if (!cancelled) load();
    });
    return () => {
      cancelled = true;
    };
  }, [load]);
  return (
    <section className="panel settings-panel">
      <div className="section-heading">
        <h2>Account and device activity</h2>
        <button className="secondary" disabled={busy} onClick={() => load()}>
          Refresh activity
        </button>
      </div>
      <p className="muted">
        Sensitive account and device operations are recorded here. An unfinished
        outcome means the operation needs investigation.
      </p>
      {error && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      {metrics && (
        <p className="muted">
          Gateway since restart: {metrics.requests} requests ·{" "}
          {metrics.serverErrors} server errors · {metrics.requestsOver500ms}{" "}
          requests over 500 ms.
        </p>
      )}
      {events.length > 0 ? (
        <div className="table-wrap responsive-table">
          <table>
            <thead>
              <tr>
                <th>Time</th>
                <th>Action</th>
                <th>Account</th>
                <th>Result</th>
              </tr>
            </thead>
            <tbody>
              {events.map((e) => (
                <tr key={e.id}>
                  <td data-label="Time">
                    {new Date(e.createdAt).toLocaleString()}
                  </td>
                  <td data-label="Action">{e.action}</td>
                  <td data-label="Account">{e.actorId}</td>
                  <td data-label="Result">
                    {e.status === 0
                      ? "Outcome unconfirmed"
                      : e.status < 400
                        ? "Completed"
                        : `Rejected (${e.status})`}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        !busy && (
          <Empty
            title="No recorded activity yet"
            text="Sensitive account and device operations will appear here once recorded."
          />
        )
      )}
      {more && (
        <button
          className="secondary"
          disabled={busy}
          onClick={() => load(events.at(-1).createdAt)}
        >
          Load earlier activity
        </button>
      )}
    </section>
  );
}
