CREATE TABLE device_capabilities (
 device_id UUID PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
 lock_supported BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE TABLE device_commands (
 id TEXT PRIMARY KEY,
 device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
 requested_by TEXT NOT NULL,
 desired_locked BOOLEAN NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('QUEUED','SENT','SUCCEEDED','FAILED','EXPIRED','CANCELLED')),
 attempts INTEGER NOT NULL DEFAULT 0,
 owner_id UUID,
 ownership_started TIMESTAMPTZ,
 next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 expires_at TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX device_commands_pending ON device_commands(next_attempt_at) WHERE status IN ('QUEUED','SENT');
CREATE INDEX device_commands_device ON device_commands(device_id,created_at DESC);
CREATE TABLE audit_events (
 id TEXT PRIMARY KEY,
 actor_id TEXT NOT NULL,
 action TEXT NOT NULL,
 target_id TEXT NOT NULL DEFAULT '',
 request_id TEXT NOT NULL,
 status INTEGER NOT NULL DEFAULT 0,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX audit_events_created ON audit_events(created_at DESC);
