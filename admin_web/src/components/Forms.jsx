import { useState } from "react";
import { ArrowRight } from "lucide-react";
import { Field } from "./shared";
export function DeviceForm({ mode, device, users, admin, onSubmit }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [assignedOwner, setAssignedOwner] = useState(device?.ownerId || "none");
  const [assetStatus, setAssetStatus] = useState(
    device?.status || "UNASSIGNED",
  );
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
          const data = Object.fromEntries(new FormData(e.currentTarget));
          if (data.locked !== undefined) {
            data.locked = e.currentTarget.querySelector(
              "input[name='locked']",
            )?.checked;
          }
          await onSubmit(data);
        } catch (err) {
          setError(err.message);
        } finally {
          setBusy(false);
        }
      }}
    >
      {error && (
        <div className="notice error" role="alert">
          {error}
        </div>
      )}
      {mode === "pair" && (
        <>
          <p className="muted">
            Use the identifier and one-time pairing code supplied with your
            tracker.
          </p>
          <Field label="Device identifier" name="identifier" required />
          <Field
            label="Pairing code"
            name="secret"
            required
            autoComplete="off"
          />
        </>
      )}
      {mode === "claim" && (
        <>
          <p className="muted">
            Enter the transfer code shared by the current owner.
          </p>
          <Field
            label="Transfer code"
            name="token"
            required
            autoComplete="off"
          />
        </>
      )}
      {["enroll", "edit"].includes(mode) && (
        <>
          <Field
            label="Device name"
            name="name"
            defaultValue={device?.name}
            required
            maxLength={100}
          />
          {mode === "enroll" && (
            <>
              <Field
                label="Hardware UUID / IMEI"
                name="deviceUuid"
                required
                pattern="[A-Za-z0-9_-]+"
                maxLength={64}
              />
              <Field
                label="Serial number"
                name="serialNumber"
                maxLength={100}
              />
            </>
          )}
          <Field
            label="Model"
            name="laptopModel"
            defaultValue={device?.laptopModel}
            maxLength={100}
          />
          <Field
            label="Asset tag"
            name="assetTag"
            defaultValue={device?.assetTag}
            maxLength={100}
          />
          {mode === "edit" && admin && users?.length > 0 && (
            <label className="field">
              <span>Assigned owner</span>
              <select
                aria-label="Assigned owner"
                name="assignedUserId"
                value={assignedOwner}
                onChange={(e) => {
                  setAssignedOwner(e.target.value);
                  if (e.target.value === "none") setAssetStatus("UNASSIGNED");
                  else if (assetStatus === "UNASSIGNED")
                    setAssetStatus("ACTIVE");
                }}
              >
                <option value="none">— Unassigned —</option>
                {users.map((u) => (
                  <option key={u.id} value={u.id}>
                    {u.fullName} · {u.email}
                  </option>
                ))}
              </select>
            </label>
          )}
          {mode === "edit" && (
            <label className="field">
              <span>Device status</span>
              <select
                aria-label="Device status"
                name="status"
                value={assetStatus}
                onChange={(e) => {
                  setAssetStatus(e.target.value);
                  if (admin && e.target.value === "UNASSIGNED")
                    setAssignedOwner("none");
                }}
              >
                {[
                  "ACTIVE",
                  "MAINTENANCE",
                  "LOST_STOLEN",
                  ...(admin || !device.ownerId ? ["UNASSIGNED"] : []),
                ].map((status) => (
                  <option key={status}>{status}</option>
                ))}
              </select>
            </label>
          )}
        </>
      )}
      {mode === "assign" && (
        <label className="field">
          <span>Assign to account</span>
          <select aria-label="Assign to account" name="userId" required defaultValue="">
            <option value="" disabled>
              Select a user
            </option>
            {users.map((u) => (
              <option key={u.id} value={u.id}>
                {u.fullName} · {u.email}
              </option>
            ))}
          </select>
        </label>
      )}
      <button className="primary" disabled={busy}>
        {busy
          ? "Saving…"
          : mode === "pair"
            ? "Connect device"
            : mode === "claim"
              ? "Accept transfer"
              : "Save device"}
        <ArrowRight size={16} />
      </button>
    </form>
  );
}

export function UserForm({ mode, targetUser, onSubmit }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError("");
        try {
          await onSubmit(Object.fromEntries(new FormData(e.currentTarget)));
        } catch (err) {
          setError(err.message);
        } finally {
          setBusy(false);
        }
      }}
    >
      {error && (
        <div className="notice error" role="alert">
          {error}
        </div>
      )}
      {mode === "createUser" && (
        <>
          <Field label="Full name" name="fullName" required maxLength={100} />
          <Field label="Email address" name="email" type="email" required />
          <Field
            label="Temporary password"
            name="password"
            type="password"
            required
            minLength={10}
            maxLength={72}
          />
          <label className="field">
            <span>Account role</span>
            <select aria-label="Account role" name="role" defaultValue="user">
              <option value="user">User (Standard)</option>
              <option value="admin">Administrator</option>
            </select>
          </label>
          <Field
            label="Phone number (optional)"
            name="phoneNumber"
            type="tel"
          />
        </>
      )}
      {mode === "editUser" && (
        <>
          <Field
            label="Full name"
            name="fullName"
            defaultValue={targetUser?.fullName}
            required
            maxLength={100}
          />
          <Field
            label="Email address"
            name="email"
            type="email"
            defaultValue={targetUser?.email}
            required
          />
          <label className="field">
            <span>Account role</span>
            <select aria-label="Account role" name="role" defaultValue={targetUser?.role || "user"}>
              <option value="user">User (Standard)</option>
              <option value="admin">Administrator</option>
            </select>
          </label>
          <Field
            label="Phone number"
            name="phoneNumber"
            type="tel"
            defaultValue={targetUser?.phoneNumber}
          />
        </>
      )}
      {mode === "resetUserPassword" && (
        <>
          <p className="muted">
            Set a new password for {targetUser?.fullName} ({targetUser?.email}).
            All their active sessions will be terminated immediately.
          </p>
          <Field
            label="New password"
            name="password"
            type="password"
            required
            minLength={10}
            maxLength={72}
            autoComplete="new-password"
          />
        </>
      )}
      <button className="primary" disabled={busy}>
        {busy
          ? "Saving…"
          : mode === "createUser"
            ? "Create user"
            : mode === "resetUserPassword"
              ? "Update password"
              : "Save changes"}
        <ArrowRight size={16} />
      </button>
    </form>
  );
}
