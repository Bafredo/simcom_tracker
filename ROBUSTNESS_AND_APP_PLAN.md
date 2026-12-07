# SIMCOMTRACK audit and end-to-end implementation plan

Date: 2026-10-09

Implementation update (2026-10-17): security/transaction, command queue, history pagination, web/native UX, audit/operations and expanded regression work are implemented. Hardware/provider/production usability gates remain explicit. See [current implementation status](docs/IMPLEMENTATION_STATUS.md) for verification and remaining work. Findings below describe the original baseline.

## Scope and evidence

This plan covers backend reliability and security, Flutter/API consistency, and a web application that supports both individual owners and administrators. It is based on source review of the Go server, storage implementations, MQTT/WebSocket services, React application, Flutter providers/models/screens, deployment SQL, and representative tracker implementations.

Findings below are source-confirmed unless marked as requiring runtime verification. No production server, SMS service, physical modem, or real user account was exercised. This is a plan, not a claim that the issues have been fixed. Preserve the existing user edit in `admin_web/src/components/FleetMap.jsx` during implementation.

Baseline checks:

- `GOTOOLCHAIN=local GOPROXY=off GOCACHE=/tmp/simcomtrack-audit-go-cache go test ./...` passes; every backend package reports no test files. This verifies compilation, not behavior or security.
- `npm run lint` succeeds with 11 warnings, including hook/dependency warnings.
- `npm run build` succeeds; the main JavaScript bundle is approximately 2.13 MB before gzip, with a large-chunk warning.
- Dart analysis of Flutter `lib` and `test` succeeds with one informational `use_build_context_synchronously` finding at `mobile/lib/screens/otp_verification_screen.dart:271`. The first sandboxed attempt failed because the analyzer needed its user cache; the approved rerun succeeded. Full Flutter runtime and hardware verification remain implementation gates.

## Product model

An individual owner must be able to register, authenticate, claim a physical tracker, view only their devices, inspect live location and history, change permitted metadata, transfer ownership, and remove a device from their account. Administrators retain enrollment, inventory, assignment, and user-directory functions.

Recommended defaults pending product decisions:

- Permit concurrent web/mobile sessions with explicit session listing and revocation. The current single-session policy means using the web app signs the mobile app out; this is an intentional policy today, but conflicts with convenient cross-platform use. If single-session remains required, implement and test it consistently across REST and WebSocket rather than silently changing it.
- Let individuals claim pre-provisioned hardware using a one-time pairing code/QR. Hardware enrollment remains an administrator/manufacturing operation. A UUID or IMEI alone is not proof of possession. If self-enrollment is desired, add a separate possession-proof enrollment flow with quotas and uniqueness checks.
- Separate pairing credentials from telemetry credentials. Claiming or transferring ownership must not reveal or replace the hardware's telemetry key without a coordinated provisioning step.
- Keep global admin/user roles for the present product. Organization tenants and organization administrators require an explicit organization model; the current repository has no tenant isolation and must not imply that it does.
- Separate ownership/asset lifecycle, connectivity, GPS-fix validity, and commanded hardware state. The existing `locked` field is set during binding and does not prove that hardware is physically locked or immobilized.
- New owners receive history from the ownership change onward by default. Earlier owners retain access only to their own authorized ownership interval, subject to retention policy. Administrators have audited access. Decide this before transfer implementation; current owner checks expose all device history to the new owner.

## Confirmed security findings

| Priority | Finding and evidence | Impact and required correction |
| --- | --- | --- |
| P0 critical | `backend/internal/handlers/auth.go:GoogleLogin` skips verification for empty IDs and `google_id_token`/`mock_token`; it accepts client-supplied email and links/fetches existing accounts. | Account takeover, including an existing admin account. Reject missing/placeholders; validate signature, issuer, configured audience, expiry and verified identity; use Google's stable `sub`; require an authenticated flow for account linking. Temporarily disable the endpoint until corrected. |
| P0 critical | `backend/internal/mqtt/client.go:ProcessTelemetry` calls `BroadcastAll`; the hub has no role/ownership authorization for these broadcasts. | Any authenticated subscriber receives other owners' locations and device metadata. Deliver only to authorized owners and admins; update permissions immediately on assignment/transfer/release. |
| P0 high | MQTT secret validation rejects mismatches only when the incoming secret is nonempty. `backend/internal/broker/broker.go` installs `auth.AllowHook`. | An enrolled UUID with an omitted secret can submit telemetry; unrestricted broker clients can subscribe to telemetry or publish commands. Require device authentication, bind broker identity/topic/payload identity, enforce topic ACLs, and restrict the backend service identity. |
| P0 high | Config/Compose contain known fallback JWT/database secrets. Hardware paths derive secrets as `sec_sim_<IMEI>`. | Predictable credentials and signing keys if deployments use repository defaults. Require production secrets, provision random per-device keys, and rotate existing credentials after compatibility checks. |
| P1 high | `MFAVerify` and `ResetPassword` use the same OTP consumer without checking purpose; `ResendOTP` creates a new challenge without consuming the previous one or enforcing its expiry. | Login/reset challenges can be used across purposes; resend leaves old codes active and can renew expired challenges. Bind purpose, user and login context; invalidate superseded codes; enforce cooldown and aggregate attempt budgets. |
| P1 high | PostgreSQL `VerifyAndConsumeOTP` performs read, attempt increment and consumption separately. Both `CompleteTransfer` implementations omit final pending/expiry/current-owner checks. Binding checks ownership before a separate unconditional update. | Concurrent OTPs/claims can succeed more than once; two owners can race; old transfer tokens can reclaim reassigned devices. Make validation and mutation atomic and invalidate pending transfers on ownership changes. |
| P1 high | REST/WS authentication proceeds when session lookup fails, skips enforcement for absent session IDs, and accepts any HMAC signing method. WebSockets never recheck token expiry; logout has no backend endpoint. | Revocation is incomplete and authentication fails open on storage errors. Enforce exact JWT policy and persisted session validity; implement revocation and WS expiry handling. |
| P1 high | `admin_web/src/components/FleetMap.jsx` interpolates device/owner strings into Mapbox `setHTML`; tokens are stored in localStorage. | Stored DOM XSS can execute within the app and steal browser tokens. Build popup DOM with textContent; remove unsafe HTML sinks, add CSP, and use an HttpOnly browser session/refresh cookie. |
| P1 high | Rate limiting trusts arbitrary `X-Forwarded-For`/`X-Real-IP`. PIN verification, pairing and transfer claims have no dedicated limits. | Header spoofing can bypass IP limits; sensitive short codes can be brute-forced. Trust only configured proxies; rate-limit by account/challenge/device plus IP and cap limiter memory. |
| P1 high | Handler-level CORS reflects origins and can overwrite the outer policy; the outer policy uses substring matching. WS origin checking always returns true. | Origin policy is ineffective. Use one exact-match allowlist, enforce WS browser origins, and explicitly support native clients without browser Origin headers. |
| P1 high | Flutter stores reusable passwords for auto-login; PIN hashing uses fixed `salt_`, has no attempt lockout, and is not scoped to account. Browser PIN configuration and mobile local PIN state differ. | Credential exposure and cross-account unlock errors. Store refresh credentials rather than passwords; use OS-protected, account-scoped app-unlock state and bounded attempts. Treat local unlock as separate from server authorization. |
| P1 high | Client HTTP/WS addresses and tracker MQTT connections use cleartext. Compose publishes database, Redis and broker management ports. | Credentials/location can travel without encryption; internal services may be reachable if host networking/firewalls permit. Use HTTPS/WSS and supported MQTT TLS; bind internal infrastructure privately and verify actual exposure during deployment. |
| P2 medium | User JSON includes active session/fingerprint fields; binding conflicts expose another owner's identity; raw database errors and SMS responses are logged/returned. Forgot-password responses differ for existing/missing accounts. | Unnecessary identity/session disclosure and account enumeration. Use public DTOs, stable error codes, generic recovery responses and redacted logs. |

Google validation reference: https://developers.google.com/identity/sign-in/web/backend-auth

WebSocket authorization/session reference: https://cheatsheetseries.owasp.org/cheatsheets/WebSocket_Security_Cheat_Sheet.html

Transport/session references: https://cheatsheetseries.owasp.org/cheatsheets/Web_Service_Security_Cheat_Sheet.html and https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html

## Confirmed bugs and reliability gaps

1. **Web live updates use the wrong envelope.** `api.connectWebSocket` delivers `{type, deviceId, timestamp, data}`. `App.jsx` reads latitude/battery/speed directly from the outer object. Handle `TELEMETRY_UPDATE` through `data`; handle revocation/ownership events explicitly and preserve the server timestamp.
2. **Web authentication does not implement the backend's state machine.** It submits only email/password and assumes every successful response contains a token. MFA returns `requiresMfa/preAuthToken`, so accounts with a phone cannot complete login. Registration, recovery, MFA and role-specific routes are missing.
3. **Web always loads administrator endpoints.** `loadData` requests `/admin/devices` and `/users` together. A regular owner receives 403 and cannot use their own dashboard. Split owner/admin data access and route access.
4. **Flutter assignment calls the wrong endpoint.** `device_focus_tab.dart` selects another user but calls `bindDevice`, which sends `userId` to the owner-binding endpoint. The backend ignores it and binds the caller; use the existing `adminAssignDevice` method with the admin assignment route. The identifier-plus-secret pairing method already exists and should be the owner flow.
5. **Missing telemetry appears live in Flutter.** `TrackerDevice.fromJson` substitutes Nairobi, 100% battery, plausible signal and `DateTime.now()` for absent data. Model missing GPS/telemetry explicitly; do not display invented location or connectivity.
6. **Connectivity and timestamps differ between clients.** Flutter uses three minutes, web map uses thirty; both live handlers can replace observation time with receipt time. Define `observedAt`, `receivedAt`, `lastSeenAt`, fix validity and online threshold in the shared contract.
7. **Telemetry loses real zeroes and validity.** Model unmarshalling changes battery zero to 100, conflates zero/missing coordinate aliases, and ignores `has_fix`. Ingest lacks coordinate/time/range validation, deduplication and replay policy. Separate heartbeat from valid position fixes and preserve explicit zeroes.
8. **Ingest can acknowledge failed persistence.** `ProcessTelemetry` returns no error; HTTP always replies ACCEPTED after calling it. MQTT subscription failures are ignored, and a failed initial connection never assigns the client to the service. Add explicit results, retry lifecycle and dependency status.
9. **WebSocket concurrency is unsafe.** Broadcast functions delete map entries and close channels under `RLock`; `BroadcastAll` can leave clients in `userClients` with a closed send channel. Concurrent delivery/unregister can panic. Serialize hub state/channel lifecycle and test under the race detector.
10. **Storage behavior differs.** Memory latest-location means last arrival while PostgreSQL means highest observation timestamp. Memory getters return some shared pointers; expired transfers mutate under `RLock`. SQL queries ignore scan/iteration errors in several list methods; writes frequently ignore affected-row counts. Define and test parity.
11. **Ownership history/credentials need lifecycle rules.** Release doesn't rotate pairing credentials or cancel pending transfers; factory release changes DB state before publishing and ignores command failure. A successful response does not confirm a reset occurred on hardware.
12. **UUID fallback can still update using the wrong identifier.** `UpdateTracker` looks up by UUID but passes the original identifier into storage's primary-ID update. Use the resolved device ID everywhere and consistent PathValue parsing.
13. **Fresh deployment schema is incomplete.** Compose mounts only `deployments/postgres/init.sql`; auth code expects columns/tables from the separately stored v2 migration. Database ping success cannot detect missing schema. Add versioned migrations and readiness checks.
14. **Startup masks database failure.** `NewStorage` silently falls back to seeded memory data. Production can appear healthy while discarding persistence on restart. Memory storage must be an explicit development/test setting; production must fail safely or become unready.
15. **Server/resource limits are missing.** Plain `ListenAndServe`, unbounded body decoding/history responses, no WS read limits/heartbeats/deadlines, synchronous per-device latest-location queries and unbounded memory history. Add bounds, context deadlines, pagination and proper shutdown.
16. **Build/deployment configuration disagrees.** `go.mod` requires Go 1.25, Docker starts with Go 1.22 and can depend on automatic toolchain download. Backend defaults HTTP to 2354/MQTT to 1883, whereas clients use HTTP 8080/MQTT 2354. Redis is configured/deployed but unused. Align documented and deployed settings; use a current compatible pinned toolchain and non-root runtime.
17. **Flutter lifecycle leaves stale state.** TrackingProvider persists above navigation, has no logout reset/disconnect operation, doesn't clear selection when the list becomes empty, swallows many failures, marks WS connected before handshake and has no reconnect recovery. Clear account state, cancel requests and refresh snapshots after reconnection.
18. **Flutter PIN can lock out a newly used device.** Server `hasPin` can suppress local setup even when the current phone has no local PIN; unlock only verifies the local PIN. Global local PIN survives account changes. Fix enrollment/unlock per account and installation, with recovery and initial-lock rules.
19. **Maps can reset the user's view on every update.** The web map recreates all markers and auto-fits bounds on updates; lazy loading and incremental marker updates are needed. Public Mapbox tokens should have origin/scope restrictions; a public token is not inherently a private secret.
20. **Hardware parsers disagree.** Arduino and host agent assume different GNSS layouts/units. Arduino speed/heading remain initialized zero in the inspected publish path; timestamps use zero. Validate captured modem responses before choosing a parser and speed conversion. OpenCPU code is a template whose final link requires vendor libraries; do not treat it as a verified deployable firmware.

## Shared API and event contract

Keep the Go modular monolith. Split handlers from authorization/use-case services and storage transactions; avoid a microservice migration during this work.

Create a versioned OpenAPI specification plus JSON examples for REST and WebSocket. Define:

- Typed public users, device summaries, locations, auth challenges and command status; never serialize storage models directly for security-sensitive responses.
- Stable `error.code`, `error.message`, request ID and consistent application/json responses. Clients distinguish 401, 403, 409, 422, 429 and 503; reserve 401 for invalid/expired sessions rather than permissions.
- Required/null/optional fields, explicit empty arrays, UUID versus hardware identifier, enums, km/h speed, degrees heading, dBm signal, and UTC RFC3339 app timestamps. Firmware wire timestamps may remain epoch seconds through a documented adapter.
- Paged device/history responses, validated ranges and maximum page/window sizes. Prefer PATCH for partial edits with explicit field presence and metadata permissions.
- `TELEMETRY_UPDATE`, `DEVICE_UPDATED`, `OWNERSHIP_CHANGED`, `COMMAND_STATUS`, and session events with event IDs/schema version and server timestamps. Send only authorized data.
- Reconnect behavior: fetch an authorized snapshot/history cursor, then apply events without regressing latest observation or retaining devices whose access was revoked.
- Capability flags/permissions for UI presentation; the server independently enforces every action.

Proposed endpoint additions (final paths defined in OpenAPI):

| Area | Contract |
| --- | --- |
| Sessions | refresh, logout, list sessions, revoke one/all; short-lived access credentials and rotating refresh credentials |
| Pairing | issue/revoke one-time pairing material for provisioned hardware; authenticated claim with possession proof |
| Device ownership | list/detail own devices, permitted metadata edits, issue/cancel/redeem transfer, detach from account |
| History | paginated range query governed by ownership intervals; bounded export if enabled |
| Commands | capability-checked request, command ID, expiry, queued/sent/acknowledged/failed state, signed hardware acknowledgement |
| Operations | separate liveness and readiness; protected metrics and audit access |

For web, use same-origin HTTPS with secure HttpOnly cookies and CSRF protection for cookie-authenticated mutations; if using bearer access tokens, keep them in memory and the rotating refresh credential in an HttpOnly cookie. Native Flutter stores refresh credentials in OS secure storage. Browser WS can use the same-origin session or a short-lived single-use WS ticket; avoid long-lived JWT query strings. Revisit expired authorization on long-lived connections.

## Delivery phases and exit gates

### Phase 0 — Reproduce, establish baselines, and contain critical paths

Deliverables:

- Regression tests for Google bypass, owner A/B REST and WS isolation, missing MQTT secret, unsafe popup content, OTP purpose/races and concurrent device claims.
- Disable insecure Google fallback and broad telemetry broadcast, then implement their corrected paths before enabling them.
- Inventory actual deployed port/environment settings, hardware credentials, database schema, backups and trusted proxy topology; capture modem GNSS/MQTT examples using a test device.
- Agree session, pairing, ownership-history and capability policies; document migration compatibility.

Exit gate: no successful authentication with fake/missing Google proof; owner A cannot observe owner B's devices; an unauthenticated MQTT client cannot publish commands or subscribe to private telemetry. Demonstrate against a local test environment, not production users.

### Phase 1 — Backend foundation, sessions, and authorization

Deliverables:

- Validated production configuration with required secrets, explicit development mode, consistent ports, exact origins and trusted proxies.
- Versioned migrations for existing and fresh databases, startup schema check, usable explicit admin bootstrap and no production demo seeds.
- Auth service with verified Google identity, safe linking, normalized unique account identifiers, purpose-bound atomic OTPs, real delivery error handling, session rotation/revocation and scoped trusted-device credentials. A fingerprint is metadata, not an authentication secret.
- Rate limits/lockouts for auth, OTP delivery/verification, PIN, pairing and claims. Honor the user's trust-device choice and provide trust revocation.
- Shared owner/admin policy service applied to REST, WS and command requests; public response DTOs and audit events.
- HTTP timeouts, payload limits, panic recovery, request IDs, context-aware DB calls, graceful shutdown and separate readiness/liveness.

Exit gate: auth/authorization suites pass on PostgreSQL; OTP/session concurrency tests pass; dependency failures produce controlled errors; revoked/expired sessions stop receiving events.

### Phase 2 — Ownership, provisioning, telemetry, and hardware commands

Deliverables:

- Atomic first claim/assignment/transfer with row locks or conditional writes, affected-row checks, cryptographic token generation, hashed claim tokens, expiry, one-time consumption, uniqueness, cancellation and ownership-version checks.
- Ownership intervals and explicit history access; atomic cancellation of obsolete pairing/transfers and access removal on ownership changes.
- Separate telemetry and pairing credentials; random hardware secrets and a staged rotation/provisioning mechanism. Validate TLS support on each firmware/modem before changing deployed devices.
- One validated ingest service for HTTP/MQTT; topic/payload identity checks; preserve zero battery; validate fix/time/units; maintain heartbeat independently of valid GPS position; reject duplicates and define bounded offline replay.
- Persistence error propagation, MQTT connection/retry/subscription handling, delivery metrics, bounded queue/backpressure and durable command outbox where commands are supported.
- Serialized WS hub with read limits, heartbeats, deadlines, safe slow-client removal and ownership-aware delivery.
- Latest-state queries without N+1 lookups, paginated/downsampled history, configurable retention and consistent memory/PostgreSQL semantics.
- Separate requested/acknowledged command state. Do not show cut-off/reset as completed until verified acknowledgement; provide failure/timeout behavior and capability gating. Exclude hardware commands that cannot be safely verified from the initial individual-user release.

Exit gate: simultaneous claimers produce exactly one owner; duplicate/expired transfers and OTPs cannot succeed; invalid/no-fix telemetry never becomes a map position; DB/MQTT outages never produce false success; reconnect restores authorized state; hardware replay fixtures and selected-device tests pass.

### Phase 3 — Harmonize Flutter

Deliverables:

- Central API/session client, typed contract models, configured URLs, timeouts, stable errors and a common session-expiration handler.
- Refresh-token persistence, no reusable password storage, actual Google ID token only, account-scoped local unlock/biometric state, attempt budgets and recovery.
- Correct login/MFA/resend/PIN state transitions, including a phone with server PIN but no local PIN and account switching.
- Route owner pairing through identifier/one-time proof; route admin assignment through admin endpoints. Hide directory/admin actions for owners while handling server denials cleanly.
- Missing-fix/never-seen/stale/offline/loading/error states; use server observation times and consistent connectivity rules.
- Session-bound tracking lifecycle: disconnect and clear on logout/account changes; await WS handshake; reconnect with bounded exponential backoff/jitter; refresh snapshot on resume/reconnect; process ownership/session events.
- History date range and replay based on real valid observations, permissions and shared units.

Exit gate: Flutter analyze, unit/provider/widget tests and Android/iOS smoke runs pass; user A's state never survives into user B's session; MFA, pairing, transfer, recovery and reconnect match the API contract. Flutter web support is checked explicitly if retained as a release target.

### Phase 4 — Expand web for individual owners and retain admin tools

Deliverables:

- Split the monolithic App into authentication, authorized layout/routes, shared device components, owner workspace and admin workspace.
- Registration, password/Google sign-in, MFA/resend, recovery, session management and user-friendly authentication errors.
- Owner home with own device(s), a focused one-device view, pairing/QR entry, live map, last observation/fix quality, battery/signal, device details, permitted edits, history date filters/replay, transfer generation/claim/cancellation and account detachment.
- Admin inventory, enrollment, user assignment/unassignment, directory and fleet overview remain role-restricted; administrators can also view their own devices.
- Correct WS envelope/state handling, revocation handling, reconnect/snapshot refresh, HTTP 401 behavior and forbidden/empty/offline states.
- Safe DOM map popups, finite coordinate validation, incremental markers, stable map camera, responsive navigation, accessible forms, lazy-loaded map/history pages and environment-configured public map tokens.
- Present hardware commands only for devices with supported verified capability and acknowledgement workflow.

Exit gate: browser E2E tests pass for zero/one/multiple owned devices, admin inventory, MFA, recovery, transfer and reconnect; a regular owner makes no admin-directory requests; malicious device names render as text; mobile-sized web layout works.

### Phase 5 — End-to-end validation and rollout

Deliverables:

- CI gates: Go test/race/vet, PostgreSQL integration tests, contract compatibility, web lint/build/E2E, Flutter analyze/tests and selected firmware builds/fixtures.
- Local/staging stack with repeatable migrations, an isolated broker, mocked Google/SMS providers and a simulated authenticated tracker.
- Load/failure tests for burst telemetry, reconnect storms, slow WS clients, DB loss, broker restarts, failed SMS, long history ranges and duplicate/offline replay.
- Structured redacted logs, dependency/rejection/latency metrics, command outcomes, audit trail, retention jobs, backup and restore drills.
- HTTPS/WSS and MQTT TLS/ACL configuration; private DB/Redis/management services; non-root pinned images; deployment probes and documented port/env configuration.
- Additive migrations and temporary compatibility adapters first, then backend and clients, then staged hardware provisioning/rotation, then remove legacy fields/endpoints/default secrets.
- Back up before migration; canary with isolated test accounts/devices; verify ownership privacy before expansion. Application rollback must remain compatible with additive schema changes; failed device credential rollout requires a documented recovery path.

Exit gate: the full acceptance journey below passes in staging and with at least one supported real tracker; no P0/P1 finding remains open without an explicit tracked mitigation; restore/rollback procedures are exercised.

## Acceptance journey

1. Deploy an empty environment; migrations run and readiness becomes healthy only after schema and required dependencies are ready.
2. Bootstrap an admin safely; provision two trackers with separate random credentials and pairing codes.
3. Register users A and B in web/Flutter; complete verification and authentication according to the chosen session policy.
4. A claims tracker A and B claims tracker B. Wrong code, reused code, simultaneous claims and UUID-only claims fail safely.
5. Tracker A sends authenticated telemetry. A sees the same coordinates/units/timestamps in both apps; B receives none of A's device/location events. Admin sees the authorized fleet.
6. Send a heartbeat without GPS, real zero battery, invalid coordinates, duplicate fix and delayed buffered data. Both clients show accurate validity/freshness without inventing locations or moving latest state backwards.
7. Disconnect internet and restart the broker; clients reconnect, refresh authorized state and restore live updates without leaks or stale data.
8. A issues a transfer to B. A second concurrent redemption fails; earlier pending transfers are invalidated; A loses current device access immediately. B's history follows the agreed ownership-interval policy.
9. Logout, revoke a session and reset a password; affected REST and WS sessions stop working. OTP purpose substitution, resend replay and invalid Google IDs fail.
10. Enter HTML in a device name; web displays literal text. Spoofed proxy headers cannot reset rate-limit identity.
11. Request a supported command; verify queued/sent/acknowledged state with the test tracker, then test offline timeout and failed acknowledgement.
12. Restart backend/database and restore a backup; users, ownership and telemetry survive and clients recover predictably.

## Implementation slices

Use reviewable PRs in this dependency order:

1. Security reproductions plus Google/MQTT/WS isolation fixes and safe map popup rendering.
2. Contract, config, migrations and backend operational foundation.
3. Session/OTP/trust lifecycle with web/mobile transport conventions.
4. Atomic ownership, one-time pairing, transfer invalidation and history intervals.
5. Validated ingest, MQTT recovery and WS concurrency/reconnect behavior.
6. Flutter API/auth/tracking/unlock alignment.
7. Web owner authentication and workspace, followed by history/transfers and admin refactoring.
8. Verified commands, deployment hardening, CI, staging/hardware validation and rollout documentation.

Each slice carries behavioral regression tests and updates the contract/docs. Critical fixes should not wait for the full UI expansion. Existing user edits must be preserved, and unrelated cosmetic cleanup should stay outside these changes.
