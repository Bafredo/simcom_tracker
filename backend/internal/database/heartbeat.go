package database

import (
	"simcomtrack/backend/internal/models"
	"time"
)

func (m *MemoryStorage) SaveHeartbeat(loc *models.Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.heartbeats == nil {
		m.heartbeats = map[string]models.Location{}
	}
	old, ok := m.heartbeats[loc.DeviceID]
	copy := *loc
	if ok && loc.Timestamp.Before(old.Timestamp) {
		copy = old
	}
	copy.CreatedAt = time.Now()
	m.heartbeats[loc.DeviceID] = copy
	return nil
}
func (m *MemoryStorage) GetHeartbeat(id string) (*models.Location, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	h, ok := m.heartbeats[id]
	if !ok {
		return nil, nil
	}
	return &h, nil
}
func (p *PostgresStorage) SaveHeartbeat(loc *models.Location) error {
	_, e := p.db.Exec(`INSERT INTO device_heartbeats(device_id,observed_at,received_at,battery,signal)VALUES($1,$2,NOW(),$3,$4)ON CONFLICT(device_id)DO UPDATE SET observed_at=GREATEST(device_heartbeats.observed_at,EXCLUDED.observed_at),received_at=NOW(),battery=CASE WHEN device_heartbeats.observed_at<=EXCLUDED.observed_at THEN EXCLUDED.battery ELSE device_heartbeats.battery END,signal=CASE WHEN device_heartbeats.observed_at<=EXCLUDED.observed_at THEN EXCLUDED.signal ELSE device_heartbeats.signal END`, loc.DeviceID, loc.Timestamp, loc.Battery, loc.Signal)
	return e
}
func (p *PostgresStorage) GetHeartbeat(id string) (*models.Location, error) {
	h := &models.Location{DeviceID: id}
	e := p.db.QueryRow(`SELECT observed_at,received_at,battery,signal FROM device_heartbeats WHERE device_id=$1`, id).Scan(&h.Timestamp, &h.CreatedAt, &h.Battery, &h.Signal)
	if e != nil {
		return nil, e
	}
	return h, nil
}
