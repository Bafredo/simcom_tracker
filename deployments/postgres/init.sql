-- SIMCOMTRACK Database Initialization Script
-- Laptop Tracker Platform (PostgreSQL 13+)

-- 1. Users Table (IT Admins & Employees)
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(100) NOT NULL,
    role VARCHAR(20) DEFAULT 'user' NOT NULL, -- user, admin
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

-- 2. Laptop Tracker Devices Table
CREATE TABLE IF NOT EXISTS devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_uuid VARCHAR(64) UNIQUE NOT NULL,
    serial_number VARCHAR(100) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    laptop_model VARCHAR(100) DEFAULT '' NOT NULL,
    asset_tag VARCHAR(100) DEFAULT '' NOT NULL,
    secret VARCHAR(255) NOT NULL,
    owner_id UUID REFERENCES users(id) ON DELETE SET NULL,
    locked BOOLEAN DEFAULT false NOT NULL,
    status VARCHAR(20) DEFAULT 'UNASSIGNED' NOT NULL, -- UNASSIGNED, ACTIVE, MAINTENANCE, LOST_STOLEN
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_devices_owner_id ON devices(owner_id);
CREATE INDEX IF NOT EXISTS idx_devices_uuid ON devices(device_uuid);

-- 3. Device Locations Table (Telemetry Fixes)
CREATE TABLE IF NOT EXISTS device_locations (
    id BIGSERIAL PRIMARY KEY,
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    device_uuid VARCHAR(64) NOT NULL,
    latitude DOUBLE PRECISION NOT NULL,
    longitude DOUBLE PRECISION NOT NULL,
    speed DOUBLE PRECISION DEFAULT 0.0 NOT NULL,
    heading DOUBLE PRECISION DEFAULT 0.0 NOT NULL,
    battery INT DEFAULT 100 NOT NULL,
    signal INT DEFAULT 0 NOT NULL,
    timestamp TIMESTAMP WITH TIME ZONE NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_device_locations_device_ts ON device_locations(device_id, timestamp DESC);

-- 4. Device Transfers Table (15-min secure token transfers)
CREATE TABLE IF NOT EXISTS device_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    old_owner_id UUID REFERENCES users(id) ON DELETE SET NULL,
    new_owner_id UUID REFERENCES users(id) ON DELETE SET NULL,
    token VARCHAR(32) NOT NULL,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
    status VARCHAR(20) DEFAULT 'PENDING' NOT NULL, -- PENDING, COMPLETED, EXPIRED, CANCELLED
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_device_transfers_token ON device_transfers(token);
