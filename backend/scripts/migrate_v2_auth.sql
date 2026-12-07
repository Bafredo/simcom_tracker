-- Migration: v2 Advanced Auth, Device Fingerprinting, SMS MFA, App PIN, and Single Session
ALTER TABLE users 
    ADD COLUMN IF NOT EXISTS phone_number VARCHAR(20),
    ADD COLUMN IF NOT EXISTS phone_verified BOOLEAN DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS google_id VARCHAR(128) UNIQUE,
    ADD COLUMN IF NOT EXISTS pin_hash VARCHAR(255),
    ADD COLUMN IF NOT EXISTS active_session_id VARCHAR(64),
    ADD COLUMN IF NOT EXISTS active_device_fingerprint VARCHAR(128),
    ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS pin_set_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_users_phone ON users(phone_number);
CREATE INDEX IF NOT EXISTS idx_users_active_session ON users(active_session_id);

CREATE TABLE IF NOT EXISTS user_devices (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    fingerprint VARCHAR(128) NOT NULL,
    device_name VARCHAR(128),
    platform VARCHAR(32),
    os_version VARCHAR(64),
    is_trusted BOOLEAN DEFAULT TRUE,
    first_seen_at TIMESTAMPTZ DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_user_device UNIQUE(user_id, fingerprint)
);
CREATE INDEX IF NOT EXISTS idx_user_devices_lookup ON user_devices(user_id, fingerprint);

CREATE TABLE IF NOT EXISTS otp_verifications (
    id BIGSERIAL PRIMARY KEY,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    phone_number VARCHAR(20) NOT NULL,
    otp_code_hash VARCHAR(255) NOT NULL,
    purpose VARCHAR(32) NOT NULL,
    pre_auth_token VARCHAR(128) UNIQUE NOT NULL,
    attempts INT DEFAULT 0,
    max_attempts INT DEFAULT 3,
    consumed BOOLEAN DEFAULT FALSE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_otp_preauth ON otp_verifications(pre_auth_token);
