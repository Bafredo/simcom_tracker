import { lazy, Suspense, useState } from "react";
import { Layers, MapPin, Eye, EyeOff } from "lucide-react";
const FleetMap = lazy(() => import("./FleetMap"));
export function Brand() {
  return (
    <div className="brand">
      <span className="brand-symbol">
        <Layers size={21} />
      </span>
      <span>
        simcom<span className="brand-light">track</span>
        <small>CONNECTED. PROTECTED.</small>
      </span>
    </div>
  );
}
export function MapView(props) {
  return (
    <Suspense fallback={<div className="map-loading">Loading map…</div>}>
      <FleetMap {...props} />
    </Suspense>
  );
}
export function Field({ label, type, ...props }) {
  const [showPassword, setShowPassword] = useState(false);
  const isPassword = type === "password";

  if (isPassword) {
    return (
      <label className="field">
        <span>{label}</span>
        <div className="field-input-wrapper">
          <input
            type={showPassword ? "text" : "password"}
            {...props}
          />
          <button
            type="button"
            className="field-toggle-visibility"
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              setShowPassword((prev) => !prev);
            }}
            aria-label={showPassword ? "Hide password" : "Show password"}
            title={showPassword ? "Hide password" : "Show password"}
          >
            {showPassword ? <EyeOff size={18} /> : <Eye size={18} />}
          </button>
        </div>
      </label>
    );
  }

  return (
    <label className="field">
      <span>{label}</span>
      <input type={type} {...props} />
    </label>
  );
}
export function Empty({ title, text, action }) {
  return (
    <div className="empty-state">
      <span>
        <MapPin size={28} />
      </span>
      <h2>{title}</h2>
      <p>{text}</p>
      {action}
    </div>
  );
}
