import { Laptop, ArrowUpRight } from "lucide-react";
import { isOnline, locationOf, seenAt } from "../device";
import { Empty } from "./shared";
export default function DeviceTable({ devices, admin, onSelect, actions }) {
  return (
    <div className="panel table-wrap responsive-table">
      <table>
        <thead>
          <tr>
            <th>Device</th>
            <th>Connection</th>
            <th>{admin ? "Assigned to" : "Last signal"}</th>
            <th>Battery</th>
            <th>{actions ? "Actions" : ""}</th>
          </tr>
        </thead>
        <tbody>
          {devices.length ? (
            devices.map((d) => (
              <tr key={d.id}>
                <td data-label="Device">
                  <button className="table-device" onClick={() => onSelect(d)}>
                    <span className="mini-device">
                      <Laptop size={19} />
                    </span>
                    <span>
                      <strong>{d.name}</strong>
                      <small>{d.assetTag || d.deviceUuid}</small>
                    </span>
                  </button>
                </td>
                <td data-label="Connection">
                  <span className={`status ${isOnline(d) ? "online" : ""}`}>
                    <i />
                    {isOnline(d) ? "Online" : "Offline"}
                  </span>
                </td>
                <td data-label={admin ? "Assigned to" : "Last signal"}>
                  {admin ? (
                    d.ownerName || d.ownerEmail || (
                      <span className="muted">Unassigned</span>
                    )
                  ) : (
                    seenAt(d)
                  )}
                </td>
                <td data-label="Battery">
                  {d.battery ?? locationOf(d)?.battery ?? "—"}
                  {(d.battery ?? locationOf(d)?.battery) != null ? "%" : ""}
                </td>
                <td data-label="Actions">
                  <div className="row-actions">
                    {actions ? (
                      actions(d)
                    ) : (
                      <button
                        className="icon-button"
                        aria-label={`View ${d.name}`}
                        onClick={() => onSelect(d)}
                      >
                        <ArrowUpRight size={17} />
                      </button>
                    )}
                  </div>
                </td>
              </tr>
            ))
          ) : (
            <tr>
              <td colSpan={5}>
                <Empty
                  title="No devices here yet"
                  text="Connect a tracker or adjust your search."
                />
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}
