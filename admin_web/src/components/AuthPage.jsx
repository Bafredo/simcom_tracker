import { useEffect, useRef, useState } from "react";
import { ArrowRight, ShieldCheck } from "lucide-react";
import { api } from "../api";
import { Brand, Field } from "./shared";
function GoogleSignIn({ onSession, onError }) {
  const ref = useRef(null);
  const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID;
  useEffect(() => {
    if (!clientId) return;
    let cancelled = false;
    const initialize = () => {
      if (cancelled || !window.google || !ref.current) return;
      window.google.accounts.id.initialize({
        client_id: clientId,
        callback: async ({ credential }) => {
          try {
            onSession(await api.google(credential));
          } catch (e) {
            onError(e);
          }
        },
      });
      window.google.accounts.id.renderButton(ref.current, {
        theme: "outline",
        size: "large",
        width: 320,
      });
    };
    let script = document.querySelector("script[data-google-auth]");
    if (!script) {
      script = document.createElement("script");
      script.src = "https://accounts.google.com/gsi/client";
      script.async = true;
      script.dataset.googleAuth = "true";
      document.head.appendChild(script);
    }
    script.addEventListener("load", initialize);
    initialize();
    return () => {
      cancelled = true;
      script.removeEventListener("load", initialize);
    };
  }, [clientId, onSession, onError]);
  return clientId ? <div className="google-signin" ref={ref} /> : null;
}
export default function AuthPage({ onSession }) {
  const [mode, setMode] = useState("login");
  const [activationEmail, setActivationEmail] = useState("");
  const [challenge, setChallenge] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [resendAfter, setResendAfter] = useState(0);
  useEffect(() => {
    if (resendAfter <= 0) return;
    const timer = setTimeout(
      () => setResendAfter((value) => Math.max(0, value - 1)),
      1000,
    );
    return () => clearTimeout(timer);
  }, [resendAfter]);
  const submit = async (event) => {
    event.preventDefault();
    setBusy(true);
    setError("");
    const fields = Object.fromEntries(new FormData(event.currentTarget));
    try {
      let data;
      if (mode === "login")
        data = await api.login(fields.email, fields.password);
      if (mode === "register") {
        data = await api.register(fields);
        if (data?.requiresActivation) {
          setNotice(
            data.message ||
              "Account created! Please check your email to activate your account before signing in.",
          );
          setActivationEmail(data.email || fields.email);
          setMode("activate");
          setResendAfter(30);
          return;
        }
      }
      if (mode === "activate") {
        await api.activate({ email: fields.email, code: fields.otpCode });
        setNotice("Account activated. Sign in to continue.");
        setMode("login");
        return;
      }
      if (mode === "mfa") data = await api.verifyMfa(challenge, fields.otpCode);
      if (mode === "forgot") {
        data = await api.forgot(fields.identifier);
        setChallenge(data.preAuthToken);
        setNotice(data.message);
        setMode("reset");
        return;
      }
      if (mode === "reset") {
        await api.reset({ ...fields, preAuthToken: challenge });
        setNotice("Password updated. Sign in with your new password.");
        setMode("login");
        return;
      }
      if (data.requiresMfa) {
        setChallenge(data.preAuthToken);
        setMode("mfa");
        setResendAfter(30);
        setNotice(`Enter the code sent to ${data.maskedPhone}.`);
      } else onSession(data);
    } catch (e) {
      if (e.data?.requiresActivation) {
        setActivationEmail(e.data.email || fields.email || "");
        setMode("activate");
        setNotice("Enter your activation code, or request a new one below.");
      } else setError(e.message);
    } finally {
      setBusy(false);
    }
  };
  const switchMode = (next) => {
    setMode(next);
    setError("");
    setNotice("");
  };
  const handleGoogleError = (e) => {
    if (e.data?.requiresActivation) {
      setActivationEmail(e.data.email || "");
      setMode("activate");
      setNotice("Check your email for the activation code.");
    } else setError(e.message);
  };
  const titles = {
    activate: [
      "Activate your account.",
      "Enter the six-digit code from your email.",
    ],
    login: ["Welcome back.", "A clear view of the things that matter."],
    register: [
      "Your devices. Your peace of mind.",
      "Create an account to start tracking.",
    ],
    mfa: ["Check your messages.", "One more step to securely sign in."],
    forgot: [
      "Let’s get you back in.",
      "Enter the email or phone linked to your account.",
    ],
    reset: [
      "Choose a new password.",
      "Enter your recovery code and a new password.",
    ],
  };
  return (
    <div className="auth-page">
      <div className="auth-story">
        <Brand />
        <div>
          <span className="eyebrow">YOUR WORLD, WITHIN REACH</span>
          <h1>
            Stay connected.
            <br />
            Wherever life
            <br />
            <em>takes you.</em>
          </h1>
          <p>
            Know where your devices are, follow their journey, and keep
            everything in one secure place.
          </p>
          <div className="story-route">
            <span className="route-point" />
            <span className="route-line" />
            <span className="route-point end" />
            <span>Always a little closer.</span>
          </div>
        </div>
        <small>SIMCOMTRACK · Device intelligence</small>
      </div>
      <main className="auth-form-panel">
        <div className="auth-form">
          <span className="eyebrow">WELCOME TO SIMCOMTRACK</span>
          <h2>{titles[mode][0]}</h2>
          <p className="muted">{titles[mode][1]}</p>
          {error && (
            <div className="notice error" role="alert">
              {error}
            </div>
          )}
          {notice && <div className="notice">{notice}</div>}
          <form onSubmit={submit}>
            {mode === "register" && (
              <Field
                label="Full name"
                name="fullName"
                required
                autoComplete="name"
                maxLength={100}
              />
            )}
            {["login", "register"].includes(mode) && (
              <>
                <Field
                  label="Email address"
                  name="email"
                  type="email"
                  required
                  autoComplete="email"
                />
                <Field
                  label="Password"
                  name="password"
                  type="password"
                  required
                  minLength={mode === "register" ? 10 : 1}
                  maxLength={72}
                  autoComplete={
                    mode === "register" ? "new-password" : "current-password"
                  }
                />
              </>
            )}
            {mode === "register" && (
              <Field
                label="Recovery phone (optional)"
                name="phoneNumber"
                type="tel"
                autoComplete="tel"
                placeholder="+254…"
              />
            )}
            {mode === "forgot" && (
              <Field
                label="Email or recovery phone"
                name="identifier"
                required
              />
            )}
            {mode === "activate" && (
              <Field
                label="Email address"
                name="email"
                type="email"
                required
                autoComplete="email"
                value={activationEmail}
                onChange={(e) => setActivationEmail(e.target.value)}
              />
            )}
            {["mfa", "reset", "activate"].includes(mode) && (
              <Field
                label="Verification code"
                name="otpCode"
                required
                inputMode="numeric"
                pattern="[0-9]{6}"
                maxLength={6}
                autoComplete="one-time-code"
              />
            )}
            {mode === "reset" && (
              <Field
                label="New password"
                name="newPassword"
                type="password"
                required
                minLength={10}
                maxLength={72}
                autoComplete="new-password"
              />
            )}
            {mode === "login" && (
              <button
                type="button"
                className="text-button forgot-link"
                onClick={() => switchMode("forgot")}
              >
                Forgot password?
              </button>
            )}
            <button className="primary" disabled={busy}>
              {busy
                ? "Please wait…"
                : mode === "register"
                  ? "Create account"
                  : mode === "activate"
                    ? "Activate account"
                    : mode === "mfa"
                      ? "Verify & continue"
                      : mode === "forgot"
                        ? "Send recovery code"
                        : mode === "reset"
                          ? "Update password"
                          : "Sign in"}
              <ArrowRight size={17} />
            </button>
          </form>
          {["mfa", "activate"].includes(mode) && (
            <button
              className="text-button"
              disabled={busy || resendAfter > 0}
              onClick={async () => {
                setBusy(true);
                try {
                  const res =
                    mode === "activate"
                      ? await api.resendActivation(activationEmail)
                      : await api.resendMfa(challenge);
                  if (res.preAuthToken) setChallenge(res.preAuthToken);
                  setNotice("A new code has been sent.");
                  setResendAfter(30);
                } catch (e) {
                  setError(e.message);
                } finally {
                  setBusy(false);
                }
              }}
            >
              {resendAfter > 0
                ? `Resend code in ${resendAfter}s`
                : "Resend code"}
            </button>
          )}
          {mode === "login" && (
            <GoogleSignIn onSession={onSession} onError={handleGoogleError} />
          )}
          <p className="auth-switch">
            {mode === "login"
              ? "New to SIMCOMTRACK? "
              : "Already have an account? "}
            <button
              className="text-button"
              onClick={() =>
                switchMode(mode === "login" ? "register" : "login")
              }
            >
              {mode === "login" ? "Create an account" : "Sign in"}
            </button>
          </p>
          <div className="security-note">
            <ShieldCheck size={15} /> Your location is private to your account.
          </div>
        </div>
      </main>
    </div>
  );
}
