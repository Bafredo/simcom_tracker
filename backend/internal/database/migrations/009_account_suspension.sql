-- Existing inactive rows cannot safely be assumed to be unverified registrations.
-- Keep them suspended until an administrator explicitly enables them.
ALTER TABLE users ADD COLUMN IF NOT EXISTS disabled BOOLEAN NOT NULL DEFAULT false;
UPDATE users SET disabled = true WHERE is_active = false;
-- Retire credentials issued while the shared OTP bypass was present.
UPDATE users SET auth_version = auth_version + 1;
UPDATE sessions SET revoked = true;
UPDATE otp_verifications SET consumed = true;
