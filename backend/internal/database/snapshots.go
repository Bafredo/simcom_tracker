package database

import (
	"database/sql"
	"encoding/json"
	"simcomtrack/backend/internal/models"
	"sort"
)

func (m *MemoryStorage) DeviceSnapshots(user string, all bool) ([]models.DeviceSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	out := []models.DeviceSnapshot{}
	for _, d := range m.devByID {
		if !all && (d.OwnerID == nil || *d.OwnerID != user) {
			continue
		}
		copy := *d
		m.populateOwnerInfo(&copy)
		item := models.DeviceSnapshot{Device: copy, LockSupported: m.lockCapabilities[d.ID]}
		since, owned := m.ownedSince[d.ID]
		for _, loc := range m.locations[d.ID] {
			if !all && (!owned || loc.Timestamp.Before(since) || loc.CreatedAt.Before(since)) {
				continue
			}
			if item.LatestLocation == nil || loc.Timestamp.After(item.LatestLocation.Timestamp) {
				fix := loc
				item.LatestLocation = &fix
			}
		}
		if hb, ok := m.heartbeats[d.ID]; ok && (all || owned && !hb.CreatedAt.Before(since)) {
			stamp, battery, signal := hb.CreatedAt, hb.Battery, hb.Signal
			item.LastSeenAt = &stamp
			item.Battery = &battery
			item.Signal = &signal
		}
		for _, c := range m.commands {
			if c.DeviceID == d.ID && (all || owned && !c.CreatedAt.Before(since)) && (item.LatestCommand == nil || c.CreatedAt.After(item.LatestCommand.CreatedAt)) {
				command := *c
				item.LatestCommand = &command
			}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}
func (p *PostgresStorage) DeviceSnapshots(user string, all bool) ([]models.DeviceSnapshot, error) {
	const query = `SELECT d.id,d.device_uuid,d.serial_number,d.name,d.laptop_model,d.asset_tag,d.owner_id,COALESCE(u.email,''),COALESCE(u.full_name,''),d.locked,d.status,d.created_at,d.updated_at,d.owned_since,
 COALESCE(loc.payload,'null'),h.received_at,h.battery,h.signal,COALESCE(cap.lock_supported,false),COALESCE(command.payload,'null')
 FROM devices d LEFT JOIN users u ON u.id=d.owner_id
 LEFT JOIN LATERAL (SELECT jsonb_build_object('id',l.id,'deviceId',l.device_id,'deviceUuid',l.device_uuid,'latitude',l.latitude,'longitude',l.longitude,'speed',l.speed,'heading',l.heading,'battery',l.battery,'signal',l.signal,'timestamp',l.timestamp,'createdAt',l.created_at) AS payload FROM device_locations l WHERE l.device_id=d.id AND ($2 OR (l.timestamp>=d.owned_since AND l.created_at>=d.owned_since)) ORDER BY l.timestamp DESC,l.id DESC LIMIT 1)loc ON true
 LEFT JOIN device_heartbeats h ON h.device_id=d.id AND ($2 OR h.received_at>=d.owned_since)
 LEFT JOIN device_capabilities cap ON cap.device_id=d.id
 LEFT JOIN LATERAL (SELECT jsonb_build_object('id',c.id,'deviceId',c.device_id,'deviceUuid',d.device_uuid,'desiredLocked',c.desired_locked,'status',CASE WHEN c.status IN ('QUEUED','SENT') AND c.expires_at<=NOW() THEN 'EXPIRED' ELSE c.status END,'attempts',c.attempts,'expiresAt',c.expires_at,'createdAt',c.created_at,'updatedAt',c.updated_at)AS payload FROM device_commands c WHERE c.device_id=d.id AND ($2 OR c.created_at>=d.owned_since) ORDER BY c.created_at DESC LIMIT 1)command ON true
 WHERE ($2 OR d.owner_id::text=$1) ORDER BY d.created_at DESC,d.id`
	rows, e := p.db.Query(query, user, all)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.DeviceSnapshot{}
	for rows.Next() {
		var item models.DeviceSnapshot
		var location, command []byte
		var seen sql.NullTime
		var battery, signal sql.NullInt64
		if e = rows.Scan(&item.ID, &item.DeviceUUID, &item.SerialNumber, &item.Name, &item.LaptopModel, &item.AssetTag, &item.OwnerID, &item.OwnerEmail, &item.OwnerName, &item.Locked, &item.Status, &item.CreatedAt, &item.UpdatedAt, &item.OwnedSince, &location, &seen, &battery, &signal, &item.LockSupported, &command); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(location, &item.LatestLocation); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(command, &item.LatestCommand); e != nil {
			return nil, e
		}
		if seen.Valid {
			stamp, bat, sig := seen.Time, int(battery.Int64), int(signal.Int64)
			item.LastSeenAt = &stamp
			item.Battery = &bat
			item.Signal = &sig
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
