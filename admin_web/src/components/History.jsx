import React, {
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  Activity,
  Battery,
  Clock,
  Compass,
  Copy,
  Download,
  Gauge,
  MapPin,
  Navigation,
  Pause,
  Play,
  Repeat,
  RotateCcw,
  SkipBack,
  SkipForward,
  Zap,
} from "lucide-react";
import {
  getPresetRange,
  localRangeToIso,
  mergeHistoryPages,
} from "../history-model";
import { api } from "../api";
import { Field, MapView, Empty } from "./shared";

// Haversine distance in kilometers between two GPS points
function haversineDistanceKm(lat1, lon1, lat2, lon2) {
  if (
    !Number.isFinite(lat1) ||
    !Number.isFinite(lon1) ||
    !Number.isFinite(lat2) ||
    !Number.isFinite(lon2)
  ) {
    return 0;
  }
  const R = 6371; // Earth radius in km
  const dLat = ((lat2 - lat1) * Math.PI) / 180;
  const dLon = ((lon2 - lon1) * Math.PI) / 180;
  const a =
    Math.sin(dLat / 2) * Math.sin(dLat / 2) +
    Math.cos((lat1 * Math.PI) / 180) *
      Math.cos((lat2 * Math.PI) / 180) *
      Math.sin(dLon / 2) *
      Math.sin(dLon / 2);
  const c = 2 * Math.atan2(Math.sqrt(a), Math.sqrt(Math.max(0, 1 - a)));
  return R * c;
}

export default function History({ device }) {
  const [preset, setPreset] = useState("24h");
  const [from, setFrom] = useState(() => getPresetRange("24h").from);
  const [to, setTo] = useState(() => getPresetRange("24h").to);

  const [fixes, setFixes] = useState([]);
  const [index, setIndex] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [speedMultiplier, setSpeedMultiplier] = useState(1);
  const [loop, setLoop] = useState(true);
  const [followCamera, setFollowCamera] = useState(true);
  const [copiedCoord, setCopiedCoord] = useState(false);

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [nextCursor, setNextCursor] = useState("");
  const [loadedRange, setLoadedRange] = useState(null);

  const generation = useRef(0);
  const tableRef = useRef(null);

  useEffect(
    () => () => {
      generation.current++;
    },
    [],
  );

  // Keyboard shortcut listener: Spacebar toggles playback
  useEffect(() => {
    const handleKeyDown = (e) => {
      if (
        e.code === "Space" &&
        !e.repeat &&
        !e.target.closest("input,button,textarea,select,a,[contenteditable]") &&
        fixes.length > 1
      ) {
        e.preventDefault();
        setPlaying((p) => !p);
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [fixes.length]);

  // Load history data from server
  const load = async (append = false, customFrom = from, customTo = to) => {
    if (!device) return;
    const current = ++generation.current;
    setLoading(true);
    setError("");
    setPlaying(false);
    try {
      const range = append
        ? loadedRange
        : localRangeToIso(customFrom, customTo);
      const data = await api.getHistory(
        device.id,
        ...range,
        append ? nextCursor : "",
      );
      if (current !== generation.current) return;

      const raw = data.history || [];
      // Sort chronologically ascending for realistic, forward playback
      const sorted = [...raw].sort(
        (a, b) =>
          new Date(a.timestamp).getTime() - new Date(b.timestamp).getTime(),
      );

      const merged = mergeHistoryPages(append ? fixes : [], sorted);
      const selected = fixes[index];
      setFixes(merged);
      if (append && selected)
        setIndex(
          Math.max(
            0,
            merged.findIndex((point) =>
              point.id
                ? point.id === selected.id
                : point.timestamp === selected.timestamp,
            ),
          ),
        );
      setNextCursor(data.nextCursor || "");
      setLoadedRange(range);
      if (!append) setIndex(0);
    } catch (e) {
      if (current === generation.current) {
        setError(e.message || "Failed to load journey history");
        if (!append) setFixes([]);
      }
    } finally {
      if (current === generation.current) setLoading(false);
    }
  };

  const loadForDevice = useEffectEvent(() => {
    setFixes([]);
    setIndex(0);
    setPlaying(false);
    setNextCursor("");
    setLoadedRange(null);
    load(false);
  });
  useEffect(() => {
    let cancelled = false;
    queueMicrotask(() => {
      if (!cancelled) loadForDevice();
    });
    return () => {
      cancelled = true;
    };
  }, [device?.id]);

  // Switch preset range
  const handleSelectPreset = (pKey) => {
    setPreset(pKey);
    if (pKey !== "custom") {
      const { from: newFrom, to: newTo } = getPresetRange(pKey);
      setFrom(newFrom);
      setTo(newTo);
      load(false, newFrom, newTo);
    }
  };

  // Dynamic interval playback timer based on speed multiplier
  useEffect(() => {
    if (!playing || fixes.length === 0) return;

    // Base tick interval: 600ms divided by multiplier
    const tickMs = Math.max(35, Math.round(600 / speedMultiplier));

    const timer = setInterval(() => {
      setIndex((i) => {
        if (i >= fixes.length - 1) {
          if (loop) {
            return 0; // Seamless loop restart
          } else {
            setPlaying(false);
            return i;
          }
        }
        return i + 1;
      });
    }, tickMs);

    return () => clearInterval(timer);
  }, [playing, fixes.length, speedMultiplier, loop]);

  // Trip Summary Statistics Computation
  const tripStats = useMemo(() => {
    if (!fixes || fixes.length === 0) {
      return {
        totalDistKm: 0,
        maxSpeed: 0,
        avgSpeed: 0,
        durationMinutes: 0,
        pointCount: 0,
      };
    }

    let totalDistKm = 0;
    let maxSpeed = 0;
    let movingSpeedSum = 0;
    let movingCount = 0;

    for (let i = 0; i < fixes.length; i++) {
      const cur = fixes[i];
      if (cur.speed > maxSpeed) maxSpeed = cur.speed;
      if (cur.speed > 1) {
        movingSpeedSum += cur.speed;
        movingCount++;
      }
      if (i > 0) {
        const prev = fixes[i - 1];
        totalDistKm += haversineDistanceKm(
          prev.latitude,
          prev.longitude,
          cur.latitude,
          cur.longitude,
        );
      }
    }

    const tStart = new Date(fixes[0].timestamp).getTime();
    const tEnd = new Date(fixes[fixes.length - 1].timestamp).getTime();
    const durationMinutes = Math.max(1, Math.round((tEnd - tStart) / 60000));
    const avgSpeed = movingCount > 0 ? movingSpeedSum / movingCount : 0;

    return {
      totalDistKm,
      maxSpeed,
      avgSpeed,
      durationMinutes,
      pointCount: fixes.length,
    };
  }, [fixes]);

  // Distance traveled up to current playback index
  const distanceTraveledSoFar = useMemo(() => {
    if (!fixes || fixes.length === 0 || index === 0) return 0;
    let dist = 0;
    const limit = Math.min(index, fixes.length - 1);
    for (let i = 1; i <= limit; i++) {
      dist += haversineDistanceKm(
        fixes[i - 1].latitude,
        fixes[i - 1].longitude,
        fixes[i].latitude,
        fixes[i].longitude,
      );
    }
    return dist;
  }, [fixes, index]);

  // Export trip as CSV
  const handleExportCSV = () => {
    if (!fixes.length) return;
    const headers = "Timestamp,Latitude,Longitude,Speed_kmh,Battery_pct\n";
    const rows = fixes
      .map(
        (f) =>
          `"${new Date(f.timestamp).toISOString()}",${f.latitude},${f.longitude},${f.speed.toFixed(1)},${f.battery}`,
      )
      .join("\n");
    const blob = new Blob([headers + rows], {
      type: "text/csv;charset=utf-8;",
    });
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.setAttribute("download", `${device?.name || "device"}-history.csv`);
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    URL.revokeObjectURL(url);
  };

  const handleCopyCoords = async (lat, lon) => {
    try {
      await navigator.clipboard.writeText(
        `${lat.toFixed(6)}, ${lon.toFixed(6)}`,
      );
      setCopiedCoord(true);
      setTimeout(() => setCopiedCoord(false), 2000);
    } catch {
      setError(
        "Unable to copy coordinates. Select and copy the displayed position.",
      );
    }
  };

  if (!device) {
    return (
      <Empty
        title="Select a device first"
        text="Your location history will appear here once a tracker is connected."
      />
    );
  }

  const fix = fixes[index] || fixes[0];
  const progressPct =
    fixes.length > 1 ? Math.round((index / (fixes.length - 1)) * 100) : 0;

  return (
    <section className="history history-replay-container">
      {/* 1. Header Toolbar & Preset Filters */}
      <div className="panel history-toolbar">
        <div
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "flex-start",
            flexWrap: "wrap",
            gap: 16,
          }}
        >
          <div>
            <h2>Replay Journey · {device.name}</h2>
            <p className="muted" style={{ margin: "4px 0 0" }}>
              Follow recorded positions, speed and battery along your device’s
              journey.
            </p>
          </div>
          {fixes.length > 0 && (
            <button
              className="secondary"
              onClick={handleExportCSV}
              title="Download CSV Log"
            >
              <Download size={15} /> Export Trip CSV
            </button>
          )}
        </div>

        {/* Quick Date Range Filter Chips */}
        <div className="history-presets">
          <span
            style={{
              fontSize: 11,
              fontWeight: 600,
              color: "#415c4d",
              marginRight: 4,
            }}
          >
            Time range:
          </span>
          {[
            { id: "1h", label: "Last 1h" },
            { id: "6h", label: "Last 6h" },
            { id: "24h", label: "Last 24h" },
            { id: "today", label: "Today" },
            { id: "7d", label: "Last 7 days" },
            { id: "custom", label: "Custom Range" },
          ].map((chip) => (
            <button
              key={chip.id}
              className={`history-preset-btn ${preset === chip.id ? "active" : ""}`}
              onClick={() => handleSelectPreset(chip.id)}
            >
              {chip.label}
            </button>
          ))}
        </div>

        {preset === "custom" && (
          <div className="range-fields">
            <Field
              label="From (local)"
              type="datetime-local"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
            />
            <Field
              label="To (local)"
              type="datetime-local"
              value={to}
              onChange={(e) => setTo(e.target.value)}
            />
            <button
              className="primary"
              disabled={loading}
              onClick={() => load(false)}
            >
              {loading ? "Loading…" : "Explore"}
            </button>
          </div>
        )}
      </div>

      {error && (
        <div className="notice error" role="alert">
          {error}
        </div>
      )}

      {nextCursor && (
        <div className="notice">
          <span>
            {fixes.length.toLocaleString()} positions loaded. More are
            available.
          </span>
          <button
            className="secondary"
            disabled={loading}
            onClick={() => load(true)}
          >
            {loading ? "Loading…" : "Load more positions"}
          </button>
        </div>
      )}

      {fixes.length > 0 ? (
        <>
          {/* 2. Trip Statistics Cards */}
          <div className="trip-stats-grid">
            <div className="trip-stat-card">
              <span className="label">
                <MapPin size={13} /> Total Distance
              </span>
              <span className="value">
                {tripStats.totalDistKm < 1
                  ? (tripStats.totalDistKm * 1000).toFixed(0)
                  : tripStats.totalDistKm.toFixed(2)}
                <span className="unit">
                  {tripStats.totalDistKm < 1 ? "m" : "km"}
                </span>
              </span>
            </div>
            <div className="trip-stat-card">
              <span className="label">
                <Gauge size={13} /> Top Speed
              </span>
              <span className="value">
                {tripStats.maxSpeed.toFixed(1)}
                <span className="unit">km/h</span>
              </span>
            </div>
            <div className="trip-stat-card">
              <span className="label">
                <Activity size={13} /> Avg Speed
              </span>
              <span className="value">
                {tripStats.avgSpeed.toFixed(1)}
                <span className="unit">km/h</span>
              </span>
            </div>
            <div className="trip-stat-card">
              <span className="label">
                <Clock size={13} /> Trip Duration
              </span>
              <span className="value">
                {tripStats.durationMinutes >= 60
                  ? `${Math.floor(tripStats.durationMinutes / 60)}h ${tripStats.durationMinutes % 60}m`
                  : `${tripStats.durationMinutes}m`}
              </span>
            </div>
            <div className="trip-stat-card">
              <span className="label">
                <Zap size={13} /> Recorded Fixes
              </span>
              <span className="value">{tripStats.pointCount}</span>
            </div>
          </div>

          {/* 3. Replay Map with Dynamic Moving Marker & Polyline Splits */}
          <div className="panel" style={{ padding: 0, overflow: "hidden" }}>
            {/* Live Telemetry HUD Bar */}
            <div className="replay-hud-bar">
              <div className="replay-hud-stat">
                <Clock size={14} color="#38bdf8" />
                <span>Timestamp: </span>
                <strong>
                  {new Date(fix.timestamp).toLocaleString(undefined, {
                    dateStyle: "short",
                    timeStyle: "medium",
                  })}
                </strong>
              </div>
              <div className="replay-hud-stat">
                <Gauge size={14} color="#10b981" />
                <span>Speed: </span>
                <strong>{fix.speed.toFixed(1)} km/h</strong>
              </div>
              <div className="replay-hud-stat">
                <Battery size={14} color="#f59e0b" />
                <span>Battery: </span>
                <strong>{fix.battery}%</strong>
              </div>
              <div className="replay-hud-stat">
                <Navigation size={14} color="#a855f7" />
                <span>Progress: </span>
                <strong>
                  {distanceTraveledSoFar.toFixed(1)} /{" "}
                  {tripStats.totalDistKm.toFixed(1)} km ({progressPct}%)
                </strong>
              </div>
              <div className="replay-hud-stat">
                <MapPin size={14} color="#ec4899" />
                <button
                  className="text-button"
                  style={{
                    color: "#a5f0ca",
                    fontSize: 11,
                    padding: 0,
                    textDecoration: "none",
                  }}
                  onClick={() => handleCopyCoords(fix.latitude, fix.longitude)}
                  title="Click to copy coordinates"
                >
                  {fix.latitude.toFixed(5)}, {fix.longitude.toFixed(5)}{" "}
                  {copiedCoord ? "✓" : <Copy size={11} />}
                </button>
              </div>
            </div>

            {/* Map Canvas */}
            <div style={{ height: 480, position: "relative" }}>
              <MapView
                devices={[{ ...device, latestLocation: fix }]}
                selectedDevice={device}
                trail={fixes}
                replayIndex={index}
                followDevice={followCamera}
                onSelectPoint={(next) => {
                  setPlaying(false);
                  setIndex(next);
                }}
              />
            </div>

            {/* 4. Playback Deck Controls */}
            <div className="replay-control-deck">
              {/* Timeline Scrubber */}
              <div className="replay-timeline-row">
                <span
                  style={{
                    fontSize: 11,
                    fontFamily: "monospace",
                    color: "#64748b",
                  }}
                >
                  {index + 1} / {fixes.length}
                </span>
                <input
                  aria-label="Replay timeline scrubber"
                  type="range"
                  className="replay-scrubber"
                  min={0}
                  max={fixes.length - 1}
                  value={index}
                  onChange={(e) => {
                    setPlaying(false);
                    setIndex(Number(e.target.value));
                  }}
                />
                <span
                  style={{ fontSize: 11, color: "#176b54", fontWeight: 600 }}
                >
                  {progressPct}%
                </span>
              </div>

              {/* Action Buttons & Speed Selectors */}
              <div className="replay-action-row">
                <div className="replay-btn-group">
                  {/* Rewind */}
                  <button
                    className="replay-icon-btn"
                    title="Rewind to start"
                    onClick={() => {
                      setPlaying(false);
                      setIndex(0);
                    }}
                  >
                    <RotateCcw size={16} />
                  </button>

                  {/* Step Back */}
                  <button
                    className="replay-icon-btn"
                    title="Step backward"
                    disabled={index <= 0}
                    onClick={() => {
                      setPlaying(false);
                      setIndex((i) => Math.max(0, i - 1));
                    }}
                  >
                    <SkipBack size={16} />
                  </button>

                  {/* Main Play / Pause Button */}
                  <button
                    className="replay-icon-btn primary-play"
                    aria-label={playing ? "Pause journey" : "Play journey"}
                    disabled={fixes.length < 2}
                    title={playing ? "Pause (Space)" : "Play Journey (Space)"}
                    onClick={() => {
                      if (index >= fixes.length - 1) setIndex(0);
                      setPlaying((p) => !p);
                    }}
                  >
                    {playing ? <Pause size={20} /> : <Play size={20} />}
                  </button>

                  {/* Step Forward */}
                  <button
                    className="replay-icon-btn"
                    title="Step forward"
                    disabled={index >= fixes.length - 1}
                    onClick={() => {
                      setPlaying(false);
                      setIndex((i) => Math.min(fixes.length - 1, i + 1));
                    }}
                  >
                    <SkipForward size={16} />
                  </button>

                  {/* Loop Toggle */}
                  <button
                    className={`replay-icon-btn ${loop ? "active" : ""}`}
                    aria-pressed={loop}
                    title={
                      loop
                        ? "Loop Playback (Enabled)"
                        : "Loop Playback (Disabled)"
                    }
                    onClick={() => setLoop((l) => !l)}
                  >
                    <Repeat size={15} />
                  </button>

                  {/* Follow Camera Toggle */}
                  <button
                    className={`replay-icon-btn ${followCamera ? "active" : ""}`}
                    aria-pressed={followCamera}
                    title={
                      followCamera
                        ? "Camera Follows Vehicle (On)"
                        : "Camera Follows Vehicle (Off)"
                    }
                    onClick={() => setFollowCamera((f) => !f)}
                  >
                    <Compass size={16} />
                  </button>
                </div>

                {/* Speed Multiplier */}
                <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span
                    style={{ fontSize: 11, color: "#64748b", fontWeight: 600 }}
                  >
                    Speed:
                  </span>
                  <div className="replay-speed-selector">
                    {[0.5, 1, 2, 5, 10, 20].map((s) => (
                      <button
                        key={s}
                        className={`replay-speed-btn ${speedMultiplier === s ? "active" : ""}`}
                        onClick={() => setSpeedMultiplier(s)}
                      >
                        {s}x
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </div>
          </div>

          {/* 5. Waypoints Log Table */}
          <div className="panel table-wrap responsive-table" style={{ marginTop: 12 }}>
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                flexWrap: "wrap",
                gap: 8,
                marginBottom: 12,
              }}
            >
              <h3 style={{ margin: 0, fontSize: 14 }}>
                Waypoints Log ({fixes.length} fixes)
              </h3>
              <small className="muted">
                Click any fix to jump the replay to that position
              </small>
            </div>
            <table ref={tableRef}>
              <thead>
                <tr>
                  <th>#</th>
                  <th>Recorded at</th>
                  <th>Coordinates</th>
                  <th>Speed</th>
                  <th>Battery</th>
                  <th>Jump</th>
                </tr>
              </thead>
              <tbody>
                {fixes
                  .slice(Math.max(0, index - 5), index + 10)
                  .map((f, localIdx) => {
                    const actualIdx = Math.max(0, index - 5) + localIdx;
                    const isCurrent = actualIdx === index;
                    return (
                      <tr
                        key={f.id || actualIdx}
                        className={isCurrent ? "selected-row" : ""}
                        style={{ cursor: "pointer" }}
                        onClick={() => {
                          setPlaying(false);
                          setIndex(actualIdx);
                        }}
                      >
                        <td data-label="#">
                          <strong>{actualIdx + 1}</strong>
                        </td>
                        <td data-label="Recorded at">
                          {new Date(f.timestamp).toLocaleTimeString([], {
                            hour: "2-digit",
                            minute: "2-digit",
                            second: "2-digit",
                          })}
                        </td>
                        <td data-label="Coordinates">
                          {f.latitude.toFixed(5)}, {f.longitude.toFixed(5)}
                        </td>
                        <td data-label="Speed">
                          <span
                            style={{
                              fontWeight: f.speed > 5 ? 700 : 400,
                              color: f.speed > 80 ? "#dc2626" : "inherit",
                            }}
                          >
                            {f.speed.toFixed(1)} km/h
                          </span>
                        </td>
                        <td data-label="Battery">{f.battery}%</td>
                        <td data-label="Jump">
                          <button
                            className="text-button"
                            style={{ fontSize: 11 }}
                            onClick={(e) => {
                              e.stopPropagation();
                              setPlaying(false);
                              setIndex(actualIdx);
                            }}
                          >
                            {isCurrent ? "▶ Playing" : "Seek here"}
                          </button>
                        </td>
                      </tr>
                    );
                  })}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <Empty
          title={
            loading
              ? "Finding your journey…"
              : "No positions recorded in this range"
          }
          text="Select a time range preset above or adjust the date filter to inspect recorded locations."
        />
      )}
    </section>
  );
}
