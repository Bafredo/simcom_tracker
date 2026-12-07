export function locationOf(device) {
  const fix = device?.latestLocation;
  return fix &&
    Number.isFinite(fix.latitude) &&
    Number.isFinite(fix.longitude) &&
    Math.abs(fix.latitude) <= 90 &&
    Math.abs(fix.longitude) <= 180
    ? fix
    : null;
}
export function isOnline(device, now = Date.now()) {
  const timestamp =
    device?.lastSeenAt ||
    device?.latestLocation?.createdAt ||
    device?.latestLocation?.timestamp;
  const age = now - Date.parse(timestamp);
  return Number.isFinite(age) && age >= -300000 && age < 180000;
}
export function applyEvent(devices, event) {
  if (event.type !== "TELEMETRY_UPDATE" || !event.data) return devices;
  return devices.map((device) => {
    if (device.deviceUuid !== event.deviceId) return device;
    const fix = event.data;
    if (fix.hasFix === false)
      return {
        ...device,
        lastSeenAt: fix.receivedAt,
        battery: fix.battery,
        signal: fix.signal,
      };
    if (
      device.latestLocation &&
      Date.parse(fix.timestamp) < Date.parse(device.latestLocation.timestamp)
    )
      return device;
    return {
      ...device,
      latestLocation: fix,
      lastSeenAt: fix.receivedAt || fix.timestamp,
    };
  });
}
export function seenAt(device) {
  const stamp = device?.lastSeenAt || device?.latestLocation?.timestamp;
  if (!stamp) return "Awaiting first signal";
  const date = new Date(stamp);
  return Number.isNaN(date.valueOf())
    ? "Unknown"
    : date.toLocaleString(undefined, {
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
      });
}
