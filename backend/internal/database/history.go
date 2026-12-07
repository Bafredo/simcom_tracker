package database

import (
	"simcomtrack/backend/internal/models"
	"sort"
	"time"
)

func (m *MemoryStorage) HistoryPage(device string, from, to, after time.Time, afterID int64, limit int, since *time.Time) ([]models.Location, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []models.Location{}
	for _, l := range m.locations[device] {
		if l.Timestamp.Before(from) || l.Timestamp.After(to) || since != nil && l.CreatedAt.Before(*since) {
			continue
		}
		if !after.IsZero() && (l.Timestamp.Before(after) || l.Timestamp.Equal(after) && l.ID <= afterID) {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			return out[i].ID < out[j].ID
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (p *PostgresStorage) HistoryPage(device string, from, to, after time.Time, afterID int64, limit int, since *time.Time) ([]models.Location, error) {
	var cursor *time.Time
	if !after.IsZero() {
		cursor = &after
	}
	rows, e := p.db.Query(`SELECT id,device_id,device_uuid,latitude,longitude,speed,heading,battery,signal,timestamp,created_at FROM device_locations WHERE device_id=$1 AND timestamp>=$2 AND timestamp<=$3 AND ($4::timestamptz IS NULL OR (timestamp,id)>($4,$5)) AND ($7::timestamptz IS NULL OR created_at>=$7) ORDER BY timestamp,id LIMIT $6`, device, from, to, cursor, afterID, limit, since)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.Location{}
	for rows.Next() {
		var l models.Location
		if e = rows.Scan(&l.ID, &l.DeviceID, &l.DeviceUUID, &l.Latitude, &l.Longitude, &l.Speed, &l.Heading, &l.Battery, &l.Signal, &l.Timestamp, &l.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
