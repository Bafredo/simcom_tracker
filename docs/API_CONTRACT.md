# API contract used by both apps

Base path: `/api/v1`. JSON request bodies are limited to 64 KiB. Protected routes require `Authorization: Bearer <access token>`; a persisted, unrevoked session must match the user. Errors have a string `error` field. Unexpected server/storage errors return generic messages. Timestamps in responses are UTC RFC3339, while tracker observation timestamps are Unix seconds.

## Identity and sessions

| Endpoint | Request / behavior |
| --- | --- |
| `POST /auth/register` | `{email,password,fullName,phoneNumber?,platform?}`; regular-user registration only. Password is 10–72 UTF-8 bytes; normalized emails are unique. Phone is optional and currently Kenyan format. |
| `POST /auth/login` | `{email,password,deviceName?,platform?}`; returns a session or `{mfaRequired,preAuthToken,maskedPhone}` when SMS MFA is required. Installation fingerprint is metadata, not authentication proof. |
| `POST /auth/mfa/verify` | `{preAuthToken,otpCode,platform?,deviceName?}`; consumes a login-purpose challenge exactly once. |
| `POST /auth/mfa/resend` | `{preAuthToken}`; returns replacement challenge, invalidates the old one, and enforces expiry, cooldown and delivery limits. |
| `POST /auth/google` | `{idToken,platform?,deviceName?}`; Google must be configured, token claims must verify against its service and configured audience, and existing accounts are not implicitly linked by email. |
| `POST /auth/password/forgot` | `{identifier}`; generic response and challenge regardless of account existence. Actual recovery requires a verified phone. |
| `POST /auth/password/reset` | `{preAuthToken,otpCode,newPassword}`; reset-purpose OTP only, then revokes all sessions and challenges. |
| `POST /auth/refresh` | Native `{refreshToken}` or browser refresh cookie plus exact allowed `Origin` and `X-Simcomtrack-Client: web`. Rotates refresh credentials atomically. |
| `POST /auth/logout` | Revokes the current session and closes its live connections. |
| `GET /auth/me` | Current account, without credential hashes or internal fingerprint/session fields. |
| `GET /auth/sessions` | List current account's active sessions; no refresh hashes. |
| `DELETE /auth/sessions/{id}` | Revoke only a session belonging to the current account. |
| `POST /auth/ws-ticket` | Returns a 60-second, single-use ticket for `/ws?ticket=...`. |

Access tokens last 15 minutes; sessions last 30 days. Browser access tokens stay in memory and rotating refresh credentials stay in HttpOnly, SameSite Strict cookies (Secure in production). Native refresh credentials belong in OS secure storage. Sessions can coexist across web and phone. The old reusable password auto-login and single-session eviction model are removed.

## Devices and ownership

| Endpoint | Request / behavior |
| --- | --- |
| `GET /trackers` | Current owner's devices. Administrators receive inventory. Each item contains flattened device fields plus `{latestLocation?,lastSeenAt?,battery?,signal?,lockSupported,latestCommand?}`. Missing location is not a synthetic position. |
| `POST /admin/devices` | Administrator enrollment: `{deviceUuid,serialNumber?,name,laptopModel?,assetTag?,assignedUserId?,secret?}`. Returns `{device,secret,pairingCode}`. Only provisioning should expose the telemetry key. |
| `GET /admin/devices` | Administrator inventory. |
| `POST /admin/devices/{id}/assign` | `{userId}`; atomic administrative assignment and cancellation of stale credentials. |
| `POST /admin/devices/{id}/unassign` | Administrative removal of ownership. |
| `POST /admin/devices/{id}/pairing` | Issue replacement pairing material for unowned inventory. |
| `POST /trackers/bind` | `{identifier,secret}`; legacy field name `secret` contains the **pairing code**, not the telemetry key. Atomically claims unowned, provisioned hardware. |
| `PUT /trackers/{id}` | Owner/admin metadata: `{name,laptopModel,assetTag,status}`. Allowed statuses: `ACTIVE`, `UNASSIGNED`, `MAINTENANCE`, `LOST_STOLEN`; ownership is changed only through ownership endpoints. |
| `POST /trackers/{id}/transfer` | Issue a random 32-character transfer code, valid for 15 minutes. Replaces pending transfers. |
| `DELETE /trackers/{id}/transfer` | Cancel pending transfer. |
| `POST /trackers/claim` | `{token}`; atomically redeems an unexpired pending transfer only if the original ownership still matches. |
| `POST /trackers/{id}/unbind` | Remove device from the authorized account and invalidate ownership credentials. |
| `POST /trackers/{id}/release` | Compatibility alias for account removal; does not claim hardware reset success. |
| `DELETE /admin/devices/{id}` | Administrative permanent inventory deletion, with related records cascading. |
| `GET /users` | Administrator account directory. |

Pairing codes expire after 24 hours and transfers after 15 minutes. Codes are hashed at rest and single-use. Ownership changes trigger `OWNERSHIP_CHANGED`, prompting both apps to refetch their authorized snapshot. A new owner cannot view previous owners' positions. Current-owner history is bounded to the current ownership interval. Previous-owner archive access is not implemented.

## Telemetry and history

MQTT device username/password are the enrolled UUID and telemetry key. Allowed topics are `trackers/{uuid}/telemetry` or `devices/{uuid}/telemetry` for publish, and `trackers/{uuid}/commands` or `devices/{uuid}/command` for subscription. Wildcards, other device topics, and command publishing are denied to tracker identities. The backend uses a separate service credential.

`POST /telemetry/ingest` accepts the same payload as MQTT:

```json
{"deviceId":"TRACKER-1","secret":"provisioned-random-key","timestamp":1791547200,"latitude":-1.286389,"longitude":36.817223,"battery":0,"signal":-70,"speed":12,"heading":90,"has_fix":true}
```

Aliases `device_uuid`, `deviceUuid`, `lat`, `lng`, `lon`, and modem `csq` remain supported. Zero battery and valid zero coordinates are preserved. Send actual battery and dBm signal values; missing battery retains legacy compatibility default 100. `has_fix:false` or missing coordinate fields stores a heartbeat without creating a location. Zero timestamp uses server receipt time. Invalid ranges, positions more than five minutes in the future, and replay older than 30 days are rejected. Device/topic/payload identity must match. Deduplication and ordering preserve the latest observation when older data arrives.

`GET /trackers/{id}/history?from=<RFC3339>&to=<RFC3339>` requires an ordered range no longer than 31 days (default 24 hours), returns `{history,count,truncated,deviceId,deviceUuid,deviceName}`, and defaults to 1,000 positions per page (`limit` 1–1,000). If `nextCursor` is nonempty, repeat the same device/from/to with `cursor=<nextCursor>` until absent. Cursor ordering is `(timestamp,id)`; ownership/range checks run on every page. `truncated:true` means another page is available.

Live messages use `{type,deviceId,timestamp,data}`. `TELEMETRY_UPDATE.data` contains coordinates, observation `timestamp`, server `receivedAt`, `hasFix`, battery, signal, speed and heading. The apps consume the nested `data`, keep observation and receipt time separate, preserve last valid position on no-fix heartbeats, and refetch after reconnect. Delivery is restricted to the current owner and administrators, with session and ownership revalidation.

`GET /healthz` reports process liveness. `GET /readyz` reports database and MQTT readiness. Neither is proof of SMS delivery, modem availability, or hardware command acknowledgement.


## Commands, audits and operational state

Remote controls default to disabled (`ENABLE_HARDWARE_COMMANDS=false`). An administrator must verify firmware, certificate validation, command expiry, idempotency and physical acknowledgement before enabling a device with `PUT /admin/devices/{id}/capabilities {"lockSupported":true}`. The flag is a provisioning assertion, not automatic hardware discovery.

- `POST /trackers/{id}/commands {"locked":true}` returns **202** with `{command}`. This is a durable request, not physical success. Unsupported devices and duplicate active requests return 409; changed ownership returns 403.
- `GET /trackers/{id}/commands` returns `{lockSupported,confirmedLocked,commands}` (up to 20 recent requests, current ownership interval for owners).
- Commands move through `QUEUED`, `SENT`, then `SUCCEEDED`, `FAILED`, `EXPIRED` or `CANCELLED`. Dispatch retries at 15-second intervals, at most four attempts, with a two-minute expiry. Database records survive process restart. Ownership changes or capability removal cancel pending requests. MQTT QoS 1 can redeliver; firmware must deduplicate the command ID.
- Wire payload: `{commandId,command:"LOCK",params:{locked:true},issuedAt,expiresAt,signature}`. Signature is lowercase hex HMAC-SHA256 keyed by the device telemetry secret over `commandId + "\n" + deviceUuid + "\nLOCK\n" + lowercaseBoolean + "\n" + issuedAt + "\n" + expiresAt` (integer Unix seconds). Verify expiry and signature before applying. MQTT topics remain `devices/{uuid}/command` and `trackers/{uuid}/commands` for compatibility.
- Publish `{deviceId,secret,commandId,status:"SUCCEEDED",locked:true}` to `devices/{uuid}/ack` or `trackers/{uuid}/ack`, or POST `/telemetry/ack`. Successful acknowledgements must match the desired state and active ownership interval. Only then does the recorded lock state change. A duplicate acknowledgement is idempotent. `FAILED` reports failure without changing confirmed state.
- `COMMAND_UPDATE` uses the usual WebSocket envelope with a command in `data`. Clients refresh the authorized snapshot and poll while awaiting completion.
- `GET /admin/audit?before=<RFC3339Nano>` returns up to 100 metadata-only events in `events`. Protected writes record an intent before execution and the HTTP outcome afterwards. Status 0 is an unfinished intent; investigate it with the request ID. Passwords, OTPs, tokens and coordinates are not audit payloads.
- `GET /admin/metrics` returns process counters (`requests`, `serverErrors`, `requestsOver500ms`, `goroutines`, `heapBytes`). These reset on restart and are not a durable monitoring service.
- Session lists include `current`. Password reset, global session revocation, and sensitive account changes advance a credential generation, rejecting already-started login/recovery proofs as well as existing sessions.

The API and WebSocket also accept the `/track` prefix. Browser refresh cookies use Path `/` so root and subpath restores work. [OpenAPI route inventory and shared schemas](openapi.json) are checked against registered routes by `python3 scripts/check-contract.py`; shared client fixtures live in `contracts/device-fixtures.json`. This inventory does not generate client SDKs or exhaustively validate every response shape.


## Activation, suspension, recovery and delivery (v1.2)

Registration returns **201** with `email` and `requiresActivation: true`; it never creates a session. Email transport must be configured. A delivery failure returns 503 and leaves a pending account that can request another code; undelivered challenges are invalidated.

`POST /api/v1/auth/activate` accepts `{email, code, password?}` or `{token, password?}`. Code is exactly six ASCII digits. Password is 10–72 UTF-8 bytes. Proof consumption, optional password setup and activation commit together. Replay, expiry, exhausted attempts, changed credentials and suspension reject the proof. Resend invalidates the previous activation challenge. `POST /api/v1/auth/resend-activation` accepts `{email}` and returns a generic message for unknown/active/suspended accounts.

`GET /activate?token=...` and `GET /api/v1/auth/activate?token=...` show a confirmation page and do not mutate accounts. The form submits to `POST /activate?token=...`. This protects against email-link scanners. Caddy and Vite proxy the confirmation route, including `/track/activate`.

`isActive=false, disabled=false` means pending email activation. Administrator suspension sets `disabled=true, isActive=false`, changes the authentication generation and invalidates session/proof access. Recovery never activates an account and cannot enable a suspended account. Migration 009 conservatively suspends preexisting inactive rows because their intent cannot be safely reconstructed; administrators must review and explicitly enable legitimate pending users after deployment. New registrations are pending, not suspended.

MFA stores the phone destination only after successful SMS delivery. Email fallback stores no phone proof and never sets `phoneVerified`. Code validation is required independently of possession of `preAuthToken`. Google identity links survive password recovery; active Google users may recover by email and then use either credential method. Email/password users cannot silently link an unrelated Google identity by matching email.

Set `PUBLIC_APP_URL` to the browser application's public HTTPS URL in production (optional `/track` path). Configure Resend or certificate-verified SMTP explicitly. No provider credentials are embedded. Activation/MFA delivery is bounded and returns an error on failure. Recovery uses a bounded worker and invalidates failed deliveries. Battery notifications share the HTTP/MQTT policy, include zero battery, suppress successful delivery for six hours and retry failed delivery after one minute on subsequent telemetry. This throttle is process-local; a restart can produce a duplicate notification.

Migration 009 also increments all authentication generations and revokes pre-upgrade sessions and OTP challenges. Users must sign in again; pending users need a new challenge after an administrator reviews their status. Phone recovery only resolves one active, verified account; shared numbers must use email recovery.
