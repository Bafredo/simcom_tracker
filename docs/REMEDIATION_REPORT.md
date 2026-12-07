# Remediation implementation and verification

Date: 2026-10-17. Changes are in the working tree; no production rollout or provider-account changes were performed.

The confirmed account-takeover regression and broken activation paths have been repaired. The implementation is ready for staging acceptance. A universal 10/10 or zero-edge-case guarantee is not supported: real providers, production operations and physical devices still require the acceptance checks in REMEDIATION_ROLLOUT.md.

## Implemented

- Strict six-digit OTP verification in handlers and both storage implementations. Empty-code bearer proof is limited to activation. Regression tests reject whitespace, incorrect codes, exhausted attempts, stale generations and replay.
- Atomic activation commits proof consumption, account state and optional password together. Invalid passwords are rejected before touching the proof. Email+code works for web and Flutter. Concurrent activation has one winner in memory and PostgreSQL.
- GET activation links only show confirmation; explicit POST performs activation. Confirmation pages are responsive, escaped and do not automatically redirect. Root, API and `/track` routing work behind Caddy and Vite. The narrowly scoped opaque-Origin form exception grants no credentialed CORS access and is covered by negative tests.
- Administrator suspension is separate from pending email activation. Recovery does not activate accounts, suspension prevents self-reactivation, and access/refresh validation checks current state and generation. Admin metadata/status update together, and administrators cannot suspend or demote themselves.
- Fresh bootstrap administrators are explicitly enabled. In-memory user listings now include the active, disabled and phone-verification fields, matching PostgreSQL.
- Google identity survives password setup/recovery. The handler regression test covers first Google registration, activation, email recovery, password login and Google login to the same user ID.
- MFA records the actual verification destination. Email fallback never verifies a recovery phone. Initial and resend delivery are bounded and deadline-aware; failed delivery does not issue a usable MFA challenge. Shared recovery phones cannot select an arbitrary account.
- Embedded provider credentials removed from both configuration and the SMS client. Email configuration rejects ambiguous simultaneous transports. PUBLIC_APP_URL is validated and used in links. SMTP cancellation closes an immutable raw connection; tests cover untrusted certificates and cancellation. Email HTML escapes dynamic values and rejects subject header injection.
- Security/transfer notifications use bounded, timed delivery with observable failures. HTTP and MQTT ingestion share battery alerts, including zero. Failed battery delivery retries on subsequent telemetry after one minute; success suppresses for six hours. Ownership is checked again before delivery. The throttle is process-local and a restart can duplicate an alert.
- Web activation, resend, inactive-account handling and recovery are wired to the API. Browser journeys use a local SMTP/TLS inbox with certificate verification rather than bypassing activation.
- History loads automatically, invalidates stale requests, merges older pages chronologically, deduplicates boundary fixes and preserves the selected point. Keyboard playback respects focused controls. Clipboard failures are surfaced, CSV object URLs are released, and one-point journeys cannot start playback. Low-contrast labels and an unnamed marker were corrected using accessibility tests.
- Flutter activation sends the identifying email, retains pending state after failures and supports resend and optional password. Its narrow-screen resend controls wrap, code cells fit the screen and submission avoids concurrent requests. Debug builds default to a local emulator gateway rather than production; staging/device URLs remain configurable.
- OpenAPI inventory and lifecycle documentation updated. Web lint now rejects warnings. Deployment examples pass email configuration through to the backend and derive the production public URL. Migration 009 revokes pre-upgrade sessions/challenges and conservatively preserves suspension for historical inactive accounts.

## Verification evidence

| Check | Result |
|---|---|
| Go race suite with disposable PostgreSQL, including new lifecycle/concurrency tests | Pass |
| Go vet | Pass |
| Go vulnerability scan | 0 reachable vulnerabilities; 1 advisory in a required module with no affected imported/called code |
| Web lint with warnings rejected | Pass |
| Web unit tests | 11 passed |
| Web production build | Pass |
| Browser journeys | 9 passed; activation/recovery/suspension, ownership transfer, reload/subpath, mobile layouts, tile failure, accessibility including history |
| Browser mail transport | Local certificate-verified SMTP/TLS, activation and recovery delivered through the real SMTP implementation |
| Flutter analyzer | No issues |
| Flutter tests | 34 passed, including activation API state and 320px/2x text layout |
| ESP32 firmware build | Pass; RAM 6.0%, flash 10.6% |
| Tracker C syntax checks with warnings treated as errors | Pass |
| Tracker Python tests | 4 passed |
| Tracker TLS agent compile | Pass with OpenSSL development headers extracted under /tmp; system packages unchanged |
| API contract inventory | 57 operations; schema references valid |
| Compose and Caddy validation | Pass with disposable configuration |
| HTTPS container smoke | Pass: trusted local CA, security headers, readiness, protected routes, root/subpath assets and activation GET/POST routing |
| Whitespace/conflict checks | Pass |

The browser server uses memory storage. PostgreSQL concurrency/privacy/lifecycle coverage runs separately in the Go suite. These checks are targeted evidence, not a claim of complete execution coverage for all 57 operations.

## Remaining release gates

1. Rotate the exposed credentials at provider consoles and configure the replacements securely. Removing defaults does not revoke their history or provider access.
2. Review historical inactive accounts before migration rollout; all pre-upgrade sessions and OTPs will be invalidated. Review prior authentication logs and reset affected credentials where necessary.
3. Verify staging Google, email and SMS provider delivery/fallback using controlled accounts. Mock Google proof tests establish application behavior but do not validate a real OAuth client configuration.
4. Complete tracker and Android/iOS physical acceptance. No hardware was available. Keep hardware controls disabled until real command expiry/retry/acknowledgement and transfer-during-dispatch checks pass.
5. Rehearse production backup restore, migration and rollback, then monitor the rollout. The local HTTPS smoke is not a production deployment or restore test.

The software acceptance checks above pass. Overall production readiness remains conditional on these external gates; it is not certified 10/10.
