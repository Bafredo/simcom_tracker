package database

import (
	"database/sql"
	"simcomtrack/backend/internal/models"
	"sort"
	"time"
)

func (m *MemoryStorage) BeginAudit(e models.AuditEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audits[e.ID] = e
	return nil
}
func (p *PostgresStorage) BeginAudit(e models.AuditEvent) error {
	_, err := p.db.Exec(`INSERT INTO audit_events(id,actor_id,action,target_id,request_id,created_at)VALUES($1,$2,$3,$4,$5,$6)`, e.ID, e.ActorID, e.Action, e.TargetID, e.RequestID, e.CreatedAt)
	return err
}
func (m *MemoryStorage) FinishAudit(id string, status int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.audits[id]
	if !ok {
		return sql.ErrNoRows
	}
	e.Status = status
	m.audits[id] = e
	return nil
}
func (p *PostgresStorage) FinishAudit(id string, status int) error {
	return checked(p.db.Exec(`UPDATE audit_events SET status=$2 WHERE id=$1`, id, status))
}
func (m *MemoryStorage) AuditPage(before time.Time, limit int) ([]models.AuditEvent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []models.AuditEvent{}
	for _, e := range m.audits {
		if before.IsZero() || e.CreatedAt.Before(before) {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (p *PostgresStorage) AuditPage(before time.Time, limit int) ([]models.AuditEvent, error) {
	var cursor *time.Time
	if !before.IsZero() {
		cursor = &before
	}
	rows, e := p.db.Query(`SELECT id,actor_id,action,target_id,request_id,status,created_at FROM audit_events WHERE ($1::timestamptz IS NULL OR created_at<$1) ORDER BY created_at DESC LIMIT $2`, cursor, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.AuditEvent{}
	for rows.Next() {
		var event models.AuditEvent
		if e = rows.Scan(&event.ID, &event.ActorID, &event.Action, &event.TargetID, &event.RequestID, &event.Status, &event.CreatedAt); e != nil {
			return nil, e
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

// Maintain purges only records older than the operator's configured retention.
func (m *MemoryStorage) Maintain(locationBefore, auditBefore time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, list := range m.locations {
		out := list[:0]
		for _, l := range list {
			if !l.Timestamp.Before(locationBefore) {
				out = append(out, l)
			}
		}
		m.locations[id] = out
	}
	for id, e := range m.audits {
		if e.CreatedAt.Before(auditBefore) {
			delete(m.audits, id)
		}
	}
	for id, s := range m.sessions {
		if s.ExpiresAt.Before(now.Add(-24 * time.Hour)) {
			delete(m.sessions, id)
		}
	}
	for id, o := range m.otps {
		if o.ExpiresAt.Before(now.Add(-24 * time.Hour)) {
			delete(m.otps, id)
		}
	}
	for id, p := range m.pairing {
		if p.Expires.Before(now) {
			delete(m.pairing, id)
		}
	}
	m.refreshCommandsLocked()
	for id, c := range m.commands {
		if !commandActive(c.Status) && c.CreatedAt.Before(locationBefore) {
			delete(m.commands, id)
		}
	}
	return nil
}
func (p *PostgresStorage) Maintain(locationBefore, auditBefore time.Time) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, query := range []struct {
		sql string
		arg interface{}
	}{
		{`DELETE FROM device_locations WHERE id IN (SELECT id FROM device_locations WHERE timestamp<$1 LIMIT 10000)`, locationBefore},
		{`DELETE FROM audit_events WHERE id IN (SELECT id FROM audit_events WHERE created_at<$1 LIMIT 10000)`, auditBefore},
		{`DELETE FROM sessions WHERE expires_at<$1`, time.Now().Add(-24 * time.Hour)},
		{`DELETE FROM otp_verifications WHERE expires_at<$1`, time.Now().Add(-24 * time.Hour)},
		{`DELETE FROM pairing_codes WHERE expires_at<$1`, time.Now()},
		{`DELETE FROM device_commands WHERE status NOT IN ('QUEUED','SENT') AND created_at<$1`, locationBefore},
	} {
		if _, e = tx.Exec(query.sql, query.arg); e != nil {
			return e
		}
	}
	if e = refreshCommandsSQL(tx); e != nil {
		return e
	}
	return tx.Commit()
}
