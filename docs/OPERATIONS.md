# Operations and release verification

Use one gateway process with persistent PostgreSQL. Configure independent random JWT, broker-service, database and device credentials. Keep `ENABLE_HARDWARE_COMMANDS=false` until the exact firmware/relay combination has passed physical testing. The simulator is a software protocol check only.

## Monitoring and retention

`/healthz` is process liveness; `/readyz` requires the database and MQTT subscriptions. Run `GATEWAY_URL=https://your-domain scripts/check-health.py` every minute from a monitoring host. An optional `ADMIN_ACCESS_TOKEN` enables the protected process metrics check. Supply `PREVIOUS_SERVER_ERRORS` from the preceding sample to alert on increases; counters reset at restart. Obtain/rotate this credential using the normal session policy and never place it in URLs or logs. HTTP logs carry request IDs, route patterns, status and duration without request bodies or query strings. Investigate sustained readiness loss, any growing 5xx count, increasing >500ms requests, memory growth and unfinished audit intents. The script is a monitoring probe, not a hosted alert delivery service.

Retention runs every minute. Defaults are 90 days for locations/terminal commands and 365 days for audits, configurable with positive `LOCATION_RETENTION_DAYS` and `AUDIT_RETENTION_DAYS`. PostgreSQL deletes at most 10,000 locations and audits per pass to bound transaction size. Watch the age/count of expired rows and increase maintenance capacity before intake exceeds purge throughput. Expired sessions/OTP challenges and pairing material are removed as well. History requests remain limited to 31 days per selected range and 1,000 positions per page.

## Encrypted backups and restore drill

Install PostgreSQL client tools and GnuPG. Use `.pgpass` (mode 0600) or an equivalent managed credential; do not embed passwords in scripts. Import and verify the backup recipient's public key. Keep decryption keys separately from the server.

```sh
export PGHOST=127.0.0.1 PGPORT=5432 PGUSER=simcomtrack PGDATABASE=simcomtrack
export BACKUP_RECIPIENT='<verified GPG recipient fingerprint>'
./scripts/database-backup.sh /encrypted-backups/simcomtrack-YYYYMMDD.dump.gpg
# On an isolated restore host, with its private decryption key:
./scripts/database-restore-drill.sh /encrypted-backups/simcomtrack-YYYYMMDD.dump.gpg
```

Do not delete the `mqtt_data` broker volume during upgrades. PostgreSQL dumps cover application/command state; a stopped-broker or storage-level snapshot is also needed to preserve broker sessions and in-flight messages. The backup script creates a custom-format dump, encrypts it with GPG, refuses overwrite and writes a SHA256 sidecar. Encryption checks authenticate the encrypted content; the checksum helps detect accidental file loss/corruption and is not a substitute for trusted signatures. Schedule backups and off-host replication with the deployment's scheduler and storage service. Monitor job exit status and backup age. A suggested initial policy is daily backups, 30 daily copies, monthly retention and a monthly isolated restore drill; set the actual RPO/RTO from business requirements.

The drill accepts only a loopback database host, creates a fresh uniquely named database, restores with `--exit-on-error --single-transaction`, checks migrations/users/devices and removes the drill database. It never restores into an existing database. The local 2026-10-17 drill restored seven migrations and preserved 36 users/24 devices in a temporary database. This tests logical recovery; it does not establish production RPO/RTO or recover external SMS/OAuth configuration.

## Repeatable verification

```sh
python3 scripts/check-contract.py
SIMCOMTRACK_TEST_DSN='<disposable PostgreSQL DSN>' go -C backend test -race ./...
go -C backend vet ./...
go -C backend test ./internal/database -run '^$' -bench BenchmarkFleetSnapshot1000 -benchtime=1s
```

The embedded broker persists sessions/subscriptions/in-flight messages synchronously when `MQTT_STORAGE_PATH` is set (required in production); Compose mounts a private `mqtt_data` volume. The broker integration test uses a temporary persistent store, sends authenticated telemetry, verifies signed request/acknowledgement state, restarts the broker, and verifies reconnect and fresh telemetry. TLS tests reject unknown CAs and wrong hostnames. Persistence-failure tests reject ingest rather than claiming successful storage. Google/JWK rotation and SMS failures use local mock providers. A concurrent burst regression ingests 2,000 observations across 20 simulated identities and checks that delayed replay cannot regress their latest fix. The 1,000-device in-memory snapshot benchmark measured approximately 1.11ms/op and 1.12MB allocated/op on the local i5-8365U; this is a development profile, not a PostgreSQL load result or production SLO.

Before production sign-off, run a staging load/soak profile with the expected fleet size and telemetry interval, then 2× peak for at least one hour. Measure p95 ingest/snapshot latency, database size, retained-row purge lag, queue age, reconnect time and memory. Interrupt DB and broker access, restart the gateway, rotate certificates and restore a backup. Establish thresholds before running; record measured results rather than treating passing unit tests as a capacity guarantee. Scaling replicas requires shared ticket/rate-limit/event services and an external broker.

Run `npm --prefix admin_web run build` followed by `scripts/container-smoke.sh` to build/run an isolated nonroot gateway and Caddy. The smoke test trusts Caddy’s temporary local CA and verifies HTTPS, security headers, readiness, root and `/track/` JavaScript assets, and unauthenticated API rejection. It removes its own containers/network on exit and uses explicit memory storage, so it is not a production database or public-certificate test.

## Manual acceptance gates

No tracker or Android/iOS devices were available for this delivery, as confirmed by the user. Keep these gates open:

1. Verify vendor MCU TLS certificate/hostname validation, credential storage, GNSS no-fix/clock handling, signal/battery calibration, offline replay, power loss and reconnection on the exact model. MCU plaintext development builds must never be deployed publicly.
2. Verify lock command expiry, duplicate delivery, wrong signatures, timeout, ownership change, physical relay outcome and local recovery before enabling capabilities. No generic immobilization adapter has been implemented or approved.
3. Build signed Android/iOS releases and test secure storage, optional biometrics, PIN lockout, background/resume, deep links and account changes on real devices. Flutter web is not a release target; use React for browsers.
4. Test actual Google client IDs/platform registration and actual SMS delivery/recovery for a verified Kenyan phone. Mock-provider tests do not establish provider availability.
5. Run usability sessions with representative individual owners and administrators: register, pair, find an offline device, inspect history, transfer, revoke a session and recover an account. Record completion rate, time, errors and accessibility feedback. Automated axe checks do not replace keyboard/screen-reader and user studies.
6. Verify public HTTPS/MQTT certificates and renewal, CSP, private ports, off-host backups and deployment rollback. Restore a pre-upgrade backup with the matching application when an additive-schema rollback is insufficient. Never remove production volumes to roll back.
