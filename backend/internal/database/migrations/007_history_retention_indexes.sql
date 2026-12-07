-- Support keyset history and bounded retention scans.
CREATE INDEX IF NOT EXISTS idx_locations_device_time_id ON device_locations(device_id,timestamp,id);
CREATE INDEX IF NOT EXISTS idx_locations_retention ON device_locations(timestamp);
CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_otp_expiry ON otp_verifications(expires_at);
