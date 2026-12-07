# Deployment and upgrades

## Configure an HTTPS deployment

1. Back up the database and test its restore. Preserve the existing Compose project name and `postgres_data` volume. This change retains PostgreSQL 15 rather than replacing an existing database volume with a different major version.
2. Copy `deployments/.env.example` to `deployments/.env`. Generate separate `DB_PASSWORD`, `JWT_SECRET`, and `MQTT_PASSWORD` values with `openssl rand -hex 32`. Changing an existing database's environment password does not change its stored role password: coordinate a database password change if needed.
3. Set `APP_DOMAIN` and `MQTT_DOMAIN`, configure DNS, and install a valid MQTT server certificate and key as `fullchain.pem` and `privkey.pem` in `MQTT_CERT_DIR`. Certificates must be readable by the backend's nonroot container user. Certificate changes require a backend restart.
4. Set an initial `ADMIN_EMAIL` and a strong `ADMIN_PASSWORD` (at least 12 bytes). Bootstrap creates a missing account; it does not change an existing user's password or promote an existing regular user. Remove the bootstrap password after first startup. Configure Google and TextSMS only when their account/platform setup is complete.
5. Configure `admin_web/.env` with optional `VITE_CARTO_KEY` and, if enabled, `VITE_GOOGLE_CLIENT_ID`. Build with `npm ci && npm run build` from `admin_web`.
6. From `deployments`, run `docker compose -f docker-compose.yml -f compose.production.yml config --quiet`, then `docker compose -f docker-compose.yml -f compose.production.yml up --build -d`. The production overlay requires Compose 2.24.4+ for `!override` on ports.
7. Verify HTTPS, `/healthz`, and `/readyz`, then owner and administrator journeys. Readiness requires database availability and active MQTT telemetry subscriptions. Verify that HTTP API port 8080 is not exposed publicly and MQTT port 2354 requires TLS and credentials.

Caddy handles browser HTTPS and proxies API/WebSocket traffic. The backend verifies its internal MQTT TLS connection against `MQTT_DOMAIN` while connecting to localhost. PostgreSQL remains private. The embedded broker uses synchronous Badger persistence in the separate `mqtt_data` volume; do not delete it during restart/upgrade. `MQTT_STORAGE_PATH` is required for production embedded-broker mode. Protect and back up this volume while the broker is stopped, or use a storage snapshot consistent with the database. Only the private proxy subnet may supply `X-Real-IP`; Caddy overwrites that header with its connecting client's address. Set `PROXY_SUBNET` if the default `172.30.23.0/24` conflicts with an existing network. Untrusted forwarding headers are ignored.

Production configuration rejects memory storage, missing persistent credentials, absent signing secrets, and a cleartext backend MQTT connection. Run only one backend replica: the embedded broker, WebSocket ticket registry, live connection hub, and rate limiter are process-local. A multi-replica deployment needs shared tickets/rate limits and an external broker/event transport first.

## Migration compatibility

The server embeds seven ordered SQL migrations and records completed versions in `schema_migrations`. Startup uses a transaction and advisory lock. A failed migration prevents startup rather than creating an empty replacement database. Resolve existing case-insensitive duplicate emails before applying the normalized email uniqueness index.

The new session model invalidates earlier JWT-only sessions. Existing users must sign in again. Old mobile installations should be upgraded alongside the API. Transfer credentials are now random 32-character codes, stored as SHA-256 hashes. Invalidate outstanding legacy transfers before reopening ownership flows.

Existing assigned devices receive an ownership boundary at migration time. Their older location history is retained in the database and remains available to administrators; it is conservatively hidden from owners because the legacy schema cannot establish who owned those positions. Subsequent ownership changes record intervals. The current owner API grants access only to the current interval; previous-owner archive access is not yet exposed.

Provision existing trackers with independently random telemetry keys before moving them to the authenticated broker. Pairing codes are separate and must not contain hardware keys. Old IMEI-derived keys should be rotated through a coordinated physical provisioning process. The app's remove action does not rotate, reset, or acknowledge a hardware credential change.

Migrations have no automatic downgrade. If rollout fails, stop traffic, restore the tested pre-upgrade database backup, and restore the matching old application version. Do not run `docker compose down -v` as a rollback step.

## Release checks requiring the real environment

- Backend Docker image build and Caddy configuration validation passed locally. Still verify public DNS, certificate issuance/renewal, firewall exposure and recovery in the actual deployment.
- Exercise SMS delivery, resend cooldown, invalid/expired login and reset codes, and recovery of an actual verified phone. The repository tests do not send real SMS.
- Verify Google OAuth audience and native/web platform setup with real accounts, including rejection of tokens for another client ID.
- Confirm Leaflet satellite/street tiles, HTTPS/CSP and provider usage terms in the target deployment. No Mapbox dependency remains.
- Build signed mobile releases, test secure storage and biometrics on Android/iOS devices, and verify background lock and account switching.
- Implement and verify certificate validation in the MCU modem transports. Python defaults to verified TLS; the C host agent requires an OpenSSL build and also verifies certificates/hostnames. MCU transports fail closed unless an explicit development-only build flag is provided. Vendor-specific MCU TLS remains a hardware release gate.
- Test the physical modem's GNSS no-fix heartbeat, reconnect/replay behavior, battery/signal calibration, power loss, and key provisioning. OpenCPU linking requires the vendor SDK and linker script.

Command queues, acknowledgement validation, metadata audit intents/outcomes, bounded retention, encrypted backup/restore scripts, metrics/health checks and history paging are now implemented. Schedule and monitor backups explicitly; no operator schedule is installed automatically. Organization tenants and multi-replica operation remain outside this owner/admin release. See [operations](OPERATIONS.md).

The Go module and Docker build use Go 1.27.2 or later to include patched standard-library security fixes. The Linux C agent expects the default 64-character hexadecimal enrollment key; custom telemetry keys containing JSON metacharacters are not accepted by that representative agent.
