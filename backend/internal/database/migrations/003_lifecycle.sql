CREATE UNIQUE INDEX IF NOT EXISTS users_email_normalized ON users(LOWER(TRIM(email)));
CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY,user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,refresh_hash TEXT UNIQUE NOT NULL,device_name TEXT NOT NULL DEFAULT '',created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),expires_at TIMESTAMPTZ NOT NULL,revoked BOOLEAN NOT NULL DEFAULT FALSE);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);
ALTER TABLE devices ADD COLUMN IF NOT EXISTS owned_since TIMESTAMPTZ;
UPDATE devices SET owned_since=NOW() WHERE owner_id IS NOT NULL AND owned_since IS NULL;
CREATE TABLE IF NOT EXISTS pairing_codes(device_id UUID PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,code_hash TEXT NOT NULL,expires_at TIMESTAMPTZ NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS transfer_token_unique ON device_transfers(token);
CREATE TABLE IF NOT EXISTS ownership_intervals(id BIGSERIAL PRIMARY KEY,device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,user_id UUID NOT NULL REFERENCES users(id),started_at TIMESTAMPTZ NOT NULL,ended_at TIMESTAMPTZ);
INSERT INTO ownership_intervals(device_id,user_id,started_at) SELECT id,owner_id,owned_since FROM devices WHERE owner_id IS NOT NULL;
