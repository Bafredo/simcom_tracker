import { useEffect, useRef, useState } from "react";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { isOnline, locationOf } from "../device";
function calculateBearing(lat1, lon1, lat2, lon2) {
  const dLon = ((lon2 - lon1) * Math.PI) / 180;
  const y = Math.sin(dLon) * Math.cos((lat2 * Math.PI) / 180);
  const x =
    Math.cos((lat1 * Math.PI) / 180) * Math.sin((lat2 * Math.PI) / 180) -
    Math.sin((lat1 * Math.PI) / 180) *
      Math.cos((lat2 * Math.PI) / 180) *
      Math.cos(dLon);
  const brng = (Math.atan2(y, x) * 180) / Math.PI;
  return (brng + 360) % 360;
}

export default function FleetMap({
  devices = [],
  onSelectDevice,
  selectedDevice,
  trail = [],
  followDevice = false,
  replayIndex = null,
  onSelectPoint = null,
}) {
  const container = useRef(null),
    mapRef = useRef(null),
    markers = useRef(new Map()),
    fitted = useRef(false),
    select = useRef(onSelectDevice),
    selectPoint = useRef(onSelectPoint),
    pathRef = useRef(null),
    traveledPathRef = useRef(null),
    remainingPathRef = useRef(null),
    startMarkerRef = useRef(null),
    endMarkerRef = useRef(null),
    replayMarkerRef = useRef(null),
    selection = useRef(null);
  const [status, setStatus] = useState("");
  useEffect(() => {
    select.current = onSelectDevice;
  }, [onSelectDevice]);
  useEffect(() => {
    if (!container.current || mapRef.current) return;
    let map;
    let alive = true;
    const activeMarkers = markers.current;
    try {
      map = L.map(container.current, {
        center: [-1.286389, 36.817223],
        zoom: 12,
        zoomControl: true,
        attributionControl: true,
      });
      const key = import.meta.env.VITE_CARTO_KEY;
      const carto = (style) =>
        L.tileLayer(
          `https://{s}.basemaps.cartocdn.com/rastertiles/${style}/{z}/{x}/{y}{r}.png${key ? `?key=${encodeURIComponent(key)}` : ""}`,
          {
            attribution: "&copy; OpenStreetMap contributors &copy; CARTO",
            subdomains: "abcd",
            maxZoom: 20,
          },
        );
      const dark = carto("dark_all"),
        street = carto("voyager");
      const satellite = L.tileLayer(
        "https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}",
        {
          attribution:
            "Tiles &copy; Esri &mdash; Source: Esri and imagery providers",
          maxZoom: 19,
        },
      );
      const labels = L.tileLayer(
        "https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}",
        { maxZoom: 19 },
      );
      const hybrid = L.layerGroup([satellite, labels]);
      let fallback = null;
      satellite.once("tileerror", () => {
        if (!alive || fallback) return;
        fallback = L.tileLayer(
          "https://tile.openstreetmap.org/{z}/{x}/{y}.png",
          { attribution: "&copy; OpenStreetMap contributors", maxZoom: 19 },
        );
        fallback.once("tileerror", () => {
          if (alive)
            setStatus(
              "Map tiles are unavailable. Your recorded coordinates remain in device details.",
            );
        });
        map.removeLayer(hybrid);
        fallback.addTo(map);
        setStatus("Satellite imagery is unavailable. Showing the street map.");
      });
      hybrid.addTo(map);
      L.control
        .layers(
          { Satellite: hybrid, "Dark Matter": dark, Street: street },
          null,
          { position: "topright" },
        )
        .addTo(map);
      mapRef.current = map;
    } catch {
      map?.remove();
      queueMicrotask(() => {
        if (alive)
          setStatus(
            "Map unavailable on this browser. Your coordinates remain in device details.",
          );
      });
      return () => {
        alive = false;
      };
    }
    const resize = () => map.invalidateSize();
    window.addEventListener("resize", resize);
    const observer = new ResizeObserver(resize);
    observer.observe(container.current);
    return () => {
      alive = false;
      observer.disconnect();
      window.removeEventListener("resize", resize);
      activeMarkers.forEach(({ marker }) => marker.remove());
      activeMarkers.clear();
      pathRef.current?.remove();
      pathRef.current = null;
      traveledPathRef.current?.remove();
      traveledPathRef.current = null;
      remainingPathRef.current?.remove();
      remainingPathRef.current = null;
      startMarkerRef.current?.remove();
      startMarkerRef.current = null;
      endMarkerRef.current?.remove();
      endMarkerRef.current = null;
      replayMarkerRef.current?.remove();
      replayMarkerRef.current = null;
      map.remove();
      mapRef.current = null;
    };
  }, []);
  useEffect(() => {
    selectPoint.current = onSelectPoint;
  }, [onSelectPoint]);
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    const valid = trail.filter(
      (p) => Number.isFinite(p.latitude) && Number.isFinite(p.longitude),
    );
    const points = valid.map((p) => [p.latitude, p.longitude]);

    if (replayIndex != null && valid.length > 0) {
      if (pathRef.current) {
        pathRef.current.remove();
        pathRef.current = null;
      }
      const currIdx = Math.max(0, Math.min(replayIndex, valid.length - 1));
      const traveled = points.slice(0, currIdx + 1);
      const remaining = points.slice(currIdx);

      if (traveledPathRef.current) {
        traveledPathRef.current.setLatLngs(traveled);
      } else if (traveled.length) {
        traveledPathRef.current = L.polyline(traveled, {
          color: "#0284c7",
          weight: 4.5,
          opacity: 0.95,
        }).addTo(map);
      }

      if (remainingPathRef.current) {
        remainingPathRef.current.setLatLngs(remaining);
      } else if (remaining.length) {
        remainingPathRef.current = L.polyline(remaining, {
          color: "#64748b",
          weight: 2.5,
          opacity: 0.55,
          dashArray: "6, 8",
        }).addTo(map);
      }

      const startCoord = points[0];
      if (!startMarkerRef.current && startCoord) {
        const startIcon = L.divIcon({
          className: "custom-start-pin",
          html: '<div style="width:26px;height:26px;border-radius:50%;background:#10b981;border:2px solid #fff;color:#fff;display:grid;place-items:center;font-size:11px;font-weight:700;box-shadow:0 2px 8px rgba(0,0,0,0.35)">A</div>',
          iconSize: [26, 26],
          iconAnchor: [13, 13],
        });
        startMarkerRef.current = L.marker(startCoord, {
          icon: startIcon,
          title: "Departure Point",
        }).addTo(map);
        startMarkerRef.current.bindPopup(
          `<div style="font-family:sans-serif;font-size:12px;color:#1e293b"><strong>Departure Point</strong><br/>Time: ${new Date(valid[0].timestamp).toLocaleTimeString()}<br/>Battery: ${valid[0].battery}%</div>`,
        );
      } else if (startMarkerRef.current && startCoord) {
        startMarkerRef.current.setLatLng(startCoord);
      }

      const endCoord = points[points.length - 1];
      if (!endMarkerRef.current && endCoord) {
        const endIcon = L.divIcon({
          className: "custom-end-pin",
          html: '<div style="width:26px;height:26px;border-radius:50%;background:#ef4444;border:2px solid #fff;color:#fff;display:grid;place-items:center;font-size:11px;font-weight:700;box-shadow:0 2px 8px rgba(0,0,0,0.35)">B</div>',
          iconSize: [26, 26],
          iconAnchor: [13, 13],
        });
        endMarkerRef.current = L.marker(endCoord, {
          icon: endIcon,
          title: "Destination Point",
        }).addTo(map);
        endMarkerRef.current.bindPopup(
          `<div style="font-family:sans-serif;font-size:12px;color:#1e293b"><strong>Destination Point</strong><br/>Time: ${new Date(valid[valid.length - 1].timestamp).toLocaleTimeString()}</div>`,
        );
      } else if (endMarkerRef.current && endCoord) {
        endMarkerRef.current.setLatLng(endCoord);
      }

      const currentPoint = valid[currIdx];
      let heading = 0;
      if (currIdx > 0) {
        heading = calculateBearing(
          valid[currIdx - 1].latitude,
          valid[currIdx - 1].longitude,
          currentPoint.latitude,
          currentPoint.longitude,
        );
      } else if (valid.length > 1) {
        heading = calculateBearing(
          currentPoint.latitude,
          currentPoint.longitude,
          valid[1].latitude,
          valid[1].longitude,
        );
      }
      const replayCoord = [currentPoint.latitude, currentPoint.longitude];
      const replayHtml = `
        <div class="custom-replay-marker">
          <div class="replay-pulse-ring"></div>
          <div class="replay-vehicle-pin" style="transform: rotate(${Math.round(heading)}deg);">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor">
              <polygon points="12 2 19 21 12 17 5 21 12 2" />
            </svg>
          </div>
        </div>`;
      const replayIcon = L.divIcon({
        className: "replay-div-icon",
        html: replayHtml,
        iconSize: [44, 44],
        iconAnchor: [22, 22],
      });
      if (!replayMarkerRef.current) {
        replayMarkerRef.current = L.marker(replayCoord, {
          icon: replayIcon,
          title: "Current replay position",
          alt: "Current replay position",
          zIndexOffset: 1000,
        }).addTo(map);
      } else {
        replayMarkerRef.current.setLatLng(replayCoord);
        replayMarkerRef.current.setIcon(replayIcon);
      }

      if (followDevice) {
        map.panTo(replayCoord, {
          animate: !window.matchMedia("(prefers-reduced-motion: reduce)")
            .matches,
        });
      }
    } else {
      traveledPathRef.current?.remove();
      traveledPathRef.current = null;
      remainingPathRef.current?.remove();
      remainingPathRef.current = null;
      startMarkerRef.current?.remove();
      startMarkerRef.current = null;
      endMarkerRef.current?.remove();
      endMarkerRef.current = null;
      replayMarkerRef.current?.remove();
      replayMarkerRef.current = null;

      if (pathRef.current) {
        pathRef.current.setLatLngs(points);
      } else if (points.length) {
        pathRef.current = L.polyline(points, {
          color: "#176b54",
          weight: 4,
          opacity: 0.85,
        }).addTo(map);
      }
      if (pathRef.current) {
        pathRef.current.off("click");
        pathRef.current.on("click", (event) => {
          if (!selectPoint.current || !valid.length) return;
          let nearest = 0;
          let distance = Infinity;
          valid.forEach((point, index) => {
            const next = map.distance(event.latlng, [
              point.latitude,
              point.longitude,
            ]);
            if (next < distance) {
              nearest = index;
              distance = next;
            }
          });
          selectPoint.current(nearest);
        });
      }
    }

    if (points.length > 1 && !fitted.current) {
      fitted.current = true;
      map.fitBounds(L.latLngBounds(points), { padding: [45, 45], maxZoom: 15 });
    }
  }, [trail, replayIndex, followDevice]);
  useEffect(() => {
    const map = mapRef.current;
    if (!map) return;
    const active = new Set(),
      bounds = L.latLngBounds([]);
    for (const item of devices) {
      const d = item.device || item,
        loc = locationOf(item);
      if (!loc) continue;
      const id = d.id || d.deviceUuid;
      active.add(id);
      const coords = [loc.latitude, loc.longitude];
      bounds.extend(coords);
      const chosen = selectedDevice?.id === d.id,
        online = isOnline(item);
      const pin = document.createElement("div");
      pin.style.cssText = `width:34px;height:34px;border-radius:50%;border:2px solid ${chosen ? "#fff" : online ? "#176b54" : "#b96c16"};background:${chosen ? "#176b54" : "#263e34"};color:${online ? "#8ee0b9" : "#f6c46d"};display:grid;place-items:center;font-size:22px;box-shadow:0 2px 12px #0003`;
      pin.textContent = "•";
      const icon = L.divIcon({
        className: "custom-tracker-pin",
        html: pin,
        iconSize: [34, 34],
        iconAnchor: [17, 17],
        popupAnchor: [0, -17],
      });
      let entry = markers.current.get(id);
      if (!entry) {
        const marker = L.marker(coords, {
          icon,
          title: `Show ${d.name || "tracker"}`,
          alt: d.name || "Tracker",
        }).addTo(map);
        entry = { marker, device: d };
        marker.on("click", () => select.current?.(entry.device));
        markers.current.set(id, entry);
      } else {
        entry.device = d;
        entry.marker.setLatLng(coords);
        entry.marker.setIcon(icon);
      }
      const popup = document.createElement("div");
      popup.style.cssText =
        "padding:6px;color:#263e34;font-family:DM Sans,sans-serif;min-width:160px;font-size:13px;line-height:1.5";
      for (const value of [
        d.name || "Tracker",
        d.laptopModel || d.deviceUuid,
        `${item.battery ?? loc.battery}% battery · ${item.signal ?? loc.signal} dBm`,
        `${Number(loc.speed || 0).toFixed(1)} km/h`,
      ]) {
        const line = document.createElement("div");
        line.textContent = value;
        popup.appendChild(line);
      }
      if (entry.marker.getPopup()) entry.marker.setPopupContent(popup);
      else entry.marker.bindPopup(popup);
    }
    for (const [id, entry] of markers.current)
      if (!active.has(id)) {
        entry.marker.remove();
        markers.current.delete(id);
      }
    if (bounds.isValid() && !fitted.current) {
      fitted.current = true;
      map.fitBounds(bounds, { padding: [50, 50], maxZoom: 15 });
    }
    const focused = devices.find(
        (item) => (item.device || item).id === selectedDevice?.id,
      ),
      fix = locationOf(focused);
    if (fix && (followDevice || selection.current !== selectedDevice?.id)) {
      map.panTo([fix.latitude, fix.longitude], {
        animate: !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
      });
    }
    selection.current = selectedDevice?.id;
  }, [devices, selectedDevice, followDevice]);
  return (
    <div
      style={{
        width: "100%",
        height: "100%",
        minHeight: 450,
        position: "relative",
        overflow: "hidden",
      }}
    >
      <div
        ref={container}
        role="region"
        aria-label="Device location map"
        style={{ width: "100%", height: "100%", minHeight: 450 }}
      />
      {status && (
        <div className="map-notice" role="status">
          {status}
        </div>
      )}
    </div>
  );
}
