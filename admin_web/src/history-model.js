// Format a Date in local wall-clock time for <input type="datetime-local"> (YYYY-MM-DDTHH:mm).
export function toLocalDateTimeInput(date) {
  const pad = (value) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

// Convert a preset key to local datetime-local input bounds.
export function getPresetRange(presetKey, now = new Date()) {
  let fromDate = new Date(now.getTime());
  switch (presetKey) {
    case "1h":
      fromDate = new Date(now.getTime() - 3600000);
      break;
    case "6h":
      fromDate = new Date(now.getTime() - 6 * 3600000);
      break;
    case "24h":
      fromDate = new Date(now.getTime() - 24 * 3600000);
      break;
    case "today":
      fromDate = new Date(
        now.getFullYear(),
        now.getMonth(),
        now.getDate(),
        0,
        0,
        0,
      );
      break;
    case "7d":
      fromDate = new Date(now.getTime() - 7 * 86400000);
      break;
    default:
      fromDate = new Date(now.getTime() - 24 * 3600000);
  }
  return {
    from: toLocalDateTimeInput(fromDate),
    to: toLocalDateTimeInput(new Date(now.getTime() + 60000)),
  };
}

// Convert local datetime-local values into validated UTC ISO range strings.
export function localRangeToIso(fromValue, toValue) {
  const fromDate = new Date(fromValue);
  const toDate = new Date(toValue);
  if (Number.isNaN(fromDate.getTime()) || Number.isNaN(toDate.getTime())) {
    throw new Error("Select a valid start and end date and time.");
  }
  if (fromDate.getTime() > toDate.getTime()) {
    throw new Error("Start time must be before end time.");
  }
  return [fromDate.toISOString(), toDate.toISOString()];
}

// History pages arrive newest first. Replay must stay chronological across page boundaries.
export function mergeHistoryPages(existing, incoming) {
  const points = new Map();
  for (const point of [...existing, ...incoming]) {
    const timestamp = new Date(point.timestamp).getTime();
    if (
      !Number.isFinite(timestamp) ||
      !Number.isFinite(point.latitude) ||
      !Number.isFinite(point.longitude)
    )
      continue;
    const key = point.id || `${timestamp}:${point.latitude}:${point.longitude}`;
    points.set(key, {
      ...point,
      speed: Number.isFinite(point.speed) ? point.speed : 0,
    });
  }
  return [...points.values()].sort(
    (a, b) =>
      new Date(a.timestamp) - new Date(b.timestamp) ||
      String(a.id || "").localeCompare(String(b.id || "")),
  );
}
