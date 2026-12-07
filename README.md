# SIMCOMTRACK

Private device tracking for individual owners and fleet administrators, with a Go API, PostgreSQL, authenticated MQTT, a React web app, and Flutter mobile app.

Owners can connect provisioned hardware with a one-time pairing code, view live signals and location history, edit their devices, transfer ownership, remove devices from their account, and manage concurrent sessions. Administrators also enroll hardware, issue pairing codes, manage inventory, and assign devices to accounts.

Location, connectivity, ownership, and hardware command state are separate. Removing a device from an account does not reset or wipe the hardware.

## Development

Requires Go 1.25+, Node 22.12+, and Flutter with dependencies from `mobile/pubspec.yaml`.

For an empty, temporary development gateway:

```sh
cd backend
export USE_IN_MEMORY=true
export MQTT_PASSWORD="$(openssl rand -hex 32)"
# Optional: bootstrap an administrator. No demo accounts are created.
export ADMIN_EMAIL=admin@example.test
export ADMIN_PASSWORD="$(openssl rand -hex 16)"
go run ./cmd/server
```

Memory storage is explicit and disappears on restart. Database failures never switch the server to memory storage. For persistent local development, copy `deployments/.env.example` to `deployments/.env`, generate independent secrets, and run:

```sh
cd deployments
docker compose up --build
```

Database migrations run transactionally at server startup. PostgreSQL stays inside the container network. Development HTTP and MQTT ports bind to loopback.

Run the web app in another terminal:

```sh
cd admin_web
npm ci
cp .env.example .env
# Leaflet maps work without a token; VITE_CARTO_KEY is optional.
# Set VITE_GOOGLE_CLIENT_ID only when Google sign-in is configured on the backend.
npm run dev
```

Vite proxies API and WebSocket traffic to the local gateway. Leaflet loads separately. Satellite failures switch once to a street map; a visible message explains total tile-service failure. Device details retain recorded coordinates.

Run Flutter with the gateway URL appropriate to the device:

```sh
cd mobile
flutter pub get
flutter run --dart-define=API_BASE_URL=http://10.0.2.2:8080/api/v1
```

`10.0.2.2` reaches the host from an Android emulator. Use your host's reachable address for a physical phone, and HTTPS for production. Google sign-in additionally needs `--dart-define=GOOGLE_CLIENT_ID=...` and platform OAuth configuration.

## Hardware provisioning

An administrator enrolls the hardware identifier. Enrollment returns a random telemetry `secret` and a separate, one-time `pairingCode`. Store the telemetry key on the tracker; give only the pairing code to its owner. Pairing expires after 24 hours; transfers expire after 15 minutes. Reissuing pairing or changing ownership invalidates older codes.

MQTT credentials are username = enrolled device UUID and password = telemetry key. Each tracker can publish only its own telemetry and subscribe only to its own commands. Telemetry also includes its key and matching identifier. Never derive keys from an IMEI or print them in device logs.

Firmware and Arduino builds use `TRACKER_DEVICE_SECRET`/`DEVICE_SECRET`; host agents use `TRACKER_DEVICE_SECRET` from the environment. Tracker transport must validate the production MQTT TLS certificate. The current MCU transport paths still require board-specific TLS integration and physical modem validation before production use. The OpenCPU source requires the actual SIMCom SDK; the SDK build cannot be considered deployable without vendor linking and device verification. `make -C module_app host-agent` builds the Linux agent with OpenSSL certificate and hostname verification.

## Verification

```sh
cd backend
go vet ./...
go test -race ./...
# Optional: repeat against an isolated PostgreSQL test database.
SIMCOMTRACK_TEST_DSN='postgres://user:password@localhost/test_database?sslmode=disable' go test -race ./...
```

The database test DSN must identify a disposable test database. Tests apply migrations and create test records there.

```sh
cd admin_web
npm run lint
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

Browser tests start their own temporary backend and web server on ports 18080/12354/15173. They cover owner registration, pairing, telemetry, history, transfer isolation, session revocation, narrow-screen layout, and administrator navigation.

```sh
cd mobile
flutter analyze
flutter test
```

GitHub Actions runs these checks, including PostgreSQL regression tests. The main web JavaScript bundle is approximately 278 kB before gzip, with Leaflet deferred in a separate approximately 153 kB chunk. Fonts are self-hosted.

See [deployment and upgrade instructions](docs/DEPLOYMENT.md), [API contracts](docs/API_CONTRACT.md), and [implementation status](docs/IMPLEMENTATION_STATUS.md). The original findings and longer-term plan are in [ROBUSTNESS_AND_APP_PLAN.md](ROBUSTNESS_AND_APP_PLAN.md).


Remote controls are disabled by default. Supported firmware must verify a signed, expiring command and acknowledge the actual outcome; publish success alone never marks a command successful. With no physical tracker or phones available, hardware and signed native release verification remain pending. See [current delivery report](docs/IMPLEMENTATION_STATUS.md).

Use the safe simulated tracker against enrolled test inventory:

```sh
cd backend
# Set TRACKER_DEVICE_SECRET securely in the environment; never put it in source.
go run ./cmd/tracker-simulator -device TEST-TRACKER -broker ssl://your-broker:2354
# Local development only: -broker tcp://127.0.0.1:2354 -insecure-loopback
```

The simulator acknowledges simulated lock state only and never operates a relay. For backups, monitoring, restore drills and release gates, see [operations](docs/OPERATIONS.md).
