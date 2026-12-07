import { useEffect, useState } from "react";
import { LockKeyhole, UnlockKeyhole } from "lucide-react";
import { api } from "../api";
const active = (status) => ["QUEUED", "SENT"].includes(status);
const labels = {
  QUEUED: "Waiting to send",
  SENT: "Waiting for the device",
  SUCCEEDED: "Confirmed by the device",
  FAILED: "The device could not complete this request",
  EXPIRED: "The device did not confirm in time",
  CANCELLED: "Request cancelled",
};
export default function DeviceControls({ device, onChanged }) {
  const [issued, setIssued] = useState(null),
    [error, setError] = useState(""),
    [confirming, setConfirming] = useState(false),
    [busy, setBusy] = useState(false);
  const command =
    issued &&
    (!device.latestCommand ||
      Date.parse(issued.updatedAt) > Date.parse(device.latestCommand.updatedAt))
      ? issued
      : device.latestCommand;
  const waiting = command && active(command.status);
  useEffect(() => {
    if (!waiting) return;
    let alive = true;
    const timer = setInterval(async () => {
      try {
        const data = await api.getCommands(device.id);
        if (!alive) return;
        const next = data.commands[0];
        if (next) {
          setIssued(next);
          if (!active(next.status)) onChanged();
        }
      } catch (e) {
        if (alive) setError(e.message);
      }
    }, 3000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [device.id, waiting, onChanged]);
  if (!device.lockSupported)
    return (
      <div className="remote-controls">
        <small>Remote controls are not available for this tracker.</small>
      </div>
    );
  const desired = !device.locked;
  return (
    <section className="remote-controls" aria-label="Remote controls">
      <strong>
        {command?.status !== "SUCCEEDED"
          ? "No hardware state confirmed in the latest request"
          : device.locked
            ? "Device confirmed locked"
            : "Device confirmed unlocked"}
      </strong>
      {command && (
        <p role="status">
          {labels[command.status] || command.status}
          {waiting ? " · No change has been confirmed yet." : ""}
        </p>
      )}
      {error && (
        <p role="alert" className="error-text">
          {error}
        </p>
      )}
      {confirming ? (
        <div>
          <p>
            {desired ? "Request a device lock?" : "Request a device unlock?"}{" "}
            Completion depends on the tracker receiving and confirming the
            request.
          </p>
          <div className="row-actions">
            <button
              className="primary"
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                setError("");
                try {
                  const data = await api.requestLock(device.id, desired);
                  setIssued(data.command);
                  setConfirming(false);
                  await onChanged();
                } catch (e) {
                  setError(e.message);
                } finally {
                  setBusy(false);
                }
              }}
            >
              {busy ? "Sending request…" : "Send request"}
            </button>
            <button
              className="secondary"
              disabled={busy}
              onClick={() => setConfirming(false)}
            >
              Cancel
            </button>
          </div>
        </div>
      ) : (
        <button
          className="secondary full"
          disabled={waiting || busy}
          onClick={() => setConfirming(true)}
        >
          {desired ? <LockKeyhole size={16} /> : <UnlockKeyhole size={16} />}
          Request {desired ? "lock" : "unlock"}
        </button>
      )}
    </section>
  );
}
