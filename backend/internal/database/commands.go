package database

import (
	"database/sql"
	"errors"
	"fmt"
	"simcomtrack/backend/internal/models"
	"sort"
	"time"
)

var ErrUnsupported = errors.New("this device has no verified lock capability")
var ErrForbidden = errors.New("device access changed")

func commandActive(status string) bool { return status == "QUEUED" || status == "SENT" }
func (m *MemoryStorage) SetLockCapability(id string, supported bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.devByID[id] == nil {
		return sql.ErrNoRows
	}
	m.lockCapabilities[id] = supported
	if !supported {
		for _, c := range m.commands {
			if c.DeviceID == id && commandActive(c.Status) {
				c.Status = "CANCELLED"
				c.UpdatedAt = time.Now()
			}
		}
	}
	return nil
}
func (p *PostgresStorage) SetLockCapability(id string, supported bool) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var device string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&device); e != nil {
		return e
	}
	if _, e = tx.Exec(`INSERT INTO device_capabilities(device_id,lock_supported)VALUES($1,$2)ON CONFLICT(device_id)DO UPDATE SET lock_supported=$2`, id, supported); e != nil {
		return e
	}
	if !supported {
		if _, e = tx.Exec(`UPDATE device_commands SET status='CANCELLED',updated_at=NOW() WHERE device_id=$1 AND status IN ('QUEUED','SENT')`, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (m *MemoryStorage) LockCapability(id string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.devByID[id] == nil {
		return false, sql.ErrNoRows
	}
	return m.lockCapabilities[id], nil
}
func (p *PostgresStorage) LockCapability(id string) (bool, error) {
	var supported bool
	e := p.db.QueryRow(`SELECT COALESCE((SELECT lock_supported FROM device_capabilities WHERE device_id=$1),false) FROM devices WHERE id=$1`, id).Scan(&supported)
	return supported, e
}
func (m *MemoryStorage) refreshCommandsLocked() {
	now := time.Now()
	for _, c := range m.commands {
		if !commandActive(c.Status) {
			continue
		}
		d := m.devByID[c.DeviceID]
		since, ok := m.ownedSince[c.DeviceID]
		valid := d != nil && sameOwner(d.OwnerID, c.OwnerID) && ((!ok && c.OwnershipStarted == nil) || (ok && c.OwnershipStarted != nil && since.Equal(*c.OwnershipStarted)))
		if !valid {
			c.Status = "CANCELLED"
		} else if !c.ExpiresAt.After(now) {
			c.Status = "EXPIRED"
		} else {
			continue
		}
		c.UpdatedAt = now
	}
}
func (m *MemoryStorage) QueueLock(id, user, role, commandID string, locked bool) (*models.DeviceCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	d := m.devByID[id]
	if d == nil {
		return nil, sql.ErrNoRows
	}
	if role != "admin" && (d.OwnerID == nil || *d.OwnerID != user) {
		return nil, ErrForbidden
	}
	if !m.lockCapabilities[id] {
		return nil, ErrUnsupported
	}
	for _, c := range m.commands {
		if c.DeviceID == id && commandActive(c.Status) {
			return nil, fmt.Errorf("wait for the current command to finish")
		}
	}
	now := time.Now().UTC()
	c := &models.DeviceCommand{ID: commandID, DeviceID: id, DeviceUUID: d.DeviceUUID, RequestedBy: user, DesiredLocked: locked, Status: "QUEUED", OwnerID: d.OwnerID, CreatedAt: now, UpdatedAt: now, NextAttemptAt: now, ExpiresAt: now.Add(2 * time.Minute)}
	if since, ok := m.ownedSince[id]; ok {
		c.OwnershipStarted = &since
	}
	m.commands[commandID] = c
	copy := *c
	return &copy, nil
}

const commandFields = `c.id,c.device_id,d.device_uuid,c.requested_by,c.desired_locked,c.status,c.attempts,c.owner_id,c.ownership_started,c.next_attempt_at,c.expires_at,c.created_at,c.updated_at`

func scanCommand(row interface{ Scan(...interface{}) error }) (*models.DeviceCommand, error) {
	c := &models.DeviceCommand{}
	e := row.Scan(&c.ID, &c.DeviceID, &c.DeviceUUID, &c.RequestedBy, &c.DesiredLocked, &c.Status, &c.Attempts, &c.OwnerID, &c.OwnershipStarted, &c.NextAttemptAt, &c.ExpiresAt, &c.CreatedAt, &c.UpdatedAt)
	return c, e
}
func refreshCommandsSQL(db interface {
	Exec(string, ...interface{}) (sql.Result, error)
}, devices ...string) error {
	device := ""
	if len(devices) > 0 {
		device = devices[0]
	}
	_, e := db.Exec(`UPDATE device_commands c SET status=CASE WHEN NOT (c.owner_id IS NOT DISTINCT FROM d.owner_id AND c.ownership_started IS NOT DISTINCT FROM d.owned_since) THEN 'CANCELLED' ELSE 'EXPIRED' END,updated_at=NOW() FROM devices d WHERE d.id=c.device_id AND c.status IN ('QUEUED','SENT') AND ($1='' OR c.device_id::text=$1) AND (c.expires_at<=NOW() OR NOT (c.owner_id IS NOT DISTINCT FROM d.owner_id AND c.ownership_started IS NOT DISTINCT FROM d.owned_since))`, device)
	return e
}
func (p *PostgresStorage) QueueLock(id, user, role, commandID string, locked bool) (*models.DeviceCommand, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var device string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 AND ($3='admin' OR owner_id::text=$2) FOR UPDATE`, id, user, role).Scan(&device); e != nil {
		return nil, ErrForbidden
	}
	var supported bool
	if e = tx.QueryRow(`SELECT COALESCE((SELECT lock_supported FROM device_capabilities WHERE device_id=$1),false)`, id).Scan(&supported); e != nil {
		return nil, e
	}
	if !supported {
		return nil, ErrUnsupported
	}
	if e = refreshCommandsSQL(tx, id); e != nil {
		return nil, e
	}
	var active bool
	if e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM device_commands WHERE device_id=$1 AND status IN ('QUEUED','SENT'))`, id).Scan(&active); e != nil {
		return nil, e
	}
	if active {
		return nil, fmt.Errorf("wait for the current command to finish")
	}
	if _, e = tx.Exec(`INSERT INTO device_commands(id,device_id,requested_by,desired_locked,status,owner_id,ownership_started,expires_at) SELECT $1,id,$3,$4,'QUEUED',owner_id,owned_since,NOW()+INTERVAL '2 minutes' FROM devices WHERE id=$2`, commandID, id, user, locked); e != nil {
		return nil, e
	}
	c, e := scanCommand(tx.QueryRow(`SELECT `+commandFields+` FROM device_commands c JOIN devices d ON d.id=c.device_id WHERE c.id=$1`, commandID))
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return c, nil
}
func (m *MemoryStorage) PendingCommands() ([]models.DeviceCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	out := []models.DeviceCommand{}
	for _, c := range m.commands {
		if commandActive(c.Status) && c.Attempts < 4 && !c.NextAttemptAt.After(time.Now()) {
			copy := *c
			if d := m.devByID[c.DeviceID]; d != nil {
				copy.DeviceSecret = d.Secret
				copy.CurrentOwnerID = d.OwnerID
			}
			if since, ok := m.ownedSince[c.DeviceID]; ok {
				s := since
				copy.CurrentOwnedSince = &s
			}
			out = append(out, copy)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	if len(out) > 32 {
		out = out[:32]
	}
	return out, nil
}
func (p *PostgresStorage) PendingCommands() ([]models.DeviceCommand, error) {
	if e := refreshCommandsSQL(p.db); e != nil {
		return nil, e
	}
	rows, e := p.db.Query(`SELECT ` + commandFields + `,d.secret,d.owner_id,d.owned_since FROM device_commands c JOIN devices d ON d.id=c.device_id WHERE c.status IN ('QUEUED','SENT') AND c.attempts<4 AND c.next_attempt_at<=NOW() ORDER BY c.created_at LIMIT 32`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.DeviceCommand{}
	for rows.Next() {
		c := &models.DeviceCommand{}
		var owner sql.NullString
		var ownedSince sql.NullTime
		if e := rows.Scan(&c.ID, &c.DeviceID, &c.DeviceUUID, &c.RequestedBy, &c.DesiredLocked, &c.Status, &c.Attempts, &c.OwnerID, &c.OwnershipStarted, &c.NextAttemptAt, &c.ExpiresAt, &c.CreatedAt, &c.UpdatedAt, &c.DeviceSecret, &owner, &ownedSince); e != nil {
			return nil, e
		}
		if owner.Valid {
			v := owner.String
			c.CurrentOwnerID = &v
		}
		if ownedSince.Valid {
			t := ownedSince.Time
			c.CurrentOwnedSince = &t
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}
func (m *MemoryStorage) MarkCommandSent(id string, success bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	c := m.commands[id]
	if c == nil || !commandActive(c.Status) {
		return nil
	}
	c.Attempts++
	if success {
		c.Status = "SENT"
	}
	c.UpdatedAt = time.Now()
	c.NextAttemptAt = time.Now().Add(15 * time.Second)
	return nil
}
func (p *PostgresStorage) MarkCommandSent(id string, success bool) error {
	_, e := p.db.Exec(`UPDATE device_commands SET attempts=attempts+1,status=CASE WHEN $2 THEN 'SENT' ELSE status END,updated_at=NOW(),next_attempt_at=NOW()+INTERVAL '15 seconds' WHERE id=$1 AND status IN ('QUEUED','SENT') AND expires_at>NOW()`, id, success)
	return e
}
func (m *MemoryStorage) AcknowledgeCommand(device, id, status string, locked *bool) (*models.DeviceCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	c := m.commands[id]
	if c == nil || c.DeviceID != device {
		return nil, ErrForbidden
	}
	if c.Status == status {
		copy := *c
		return &copy, nil
	}
	if !commandActive(c.Status) {
		return nil, fmt.Errorf("command is no longer active")
	}
	if status != "SUCCEEDED" && status != "FAILED" {
		return nil, fmt.Errorf("invalid acknowledgement")
	}
	if status == "SUCCEEDED" {
		if locked == nil || *locked != c.DesiredLocked {
			return nil, fmt.Errorf("hardware state does not match command")
		}
		m.devByID[device].Locked = *locked
	}
	c.Status = status
	c.UpdatedAt = time.Now()
	copy := *c
	return &copy, nil
}
func (p *PostgresStorage) AcknowledgeCommand(device, id, status string, locked *bool) (*models.DeviceCommand, error) {
	if status != "SUCCEEDED" && status != "FAILED" {
		return nil, fmt.Errorf("invalid acknowledgement")
	}
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var d string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 FOR UPDATE`, device).Scan(&d); e != nil {
		return nil, e
	}
	if e = refreshCommandsSQL(tx, device); e != nil {
		return nil, e
	}
	c, e := scanCommand(tx.QueryRow(`SELECT `+commandFields+` FROM device_commands c JOIN devices d ON d.id=c.device_id WHERE c.id=$1 AND c.device_id=$2 FOR UPDATE OF c`, id, device))
	if e != nil {
		return nil, e
	}
	if c.Status == status {
		return c, tx.Commit()
	}
	if !commandActive(c.Status) {
		return nil, fmt.Errorf("command is no longer active")
	}
	if status == "SUCCEEDED" {
		if locked == nil || *locked != c.DesiredLocked {
			return nil, fmt.Errorf("hardware state does not match command")
		}
		if _, e = tx.Exec(`UPDATE devices SET locked=$2,updated_at=NOW() WHERE id=$1`, device, *locked); e != nil {
			return nil, e
		}
	}
	if _, e = tx.Exec(`UPDATE device_commands SET status=$2,updated_at=NOW() WHERE id=$1`, id, status); e != nil {
		return nil, e
	}
	c.Status = status
	c.UpdatedAt = time.Now()
	return c, tx.Commit()
}
func (m *MemoryStorage) ListDeviceCommands(device string) ([]models.DeviceCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refreshCommandsLocked()
	out := []models.DeviceCommand{}
	for _, c := range m.commands {
		if c.DeviceID == device {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}
func (p *PostgresStorage) ListDeviceCommands(device string) ([]models.DeviceCommand, error) {
	if e := refreshCommandsSQL(p.db); e != nil {
		return nil, e
	}
	rows, e := p.db.Query(`SELECT `+commandFields+` FROM device_commands c JOIN devices d ON d.id=c.device_id WHERE c.device_id=$1 ORDER BY c.created_at DESC LIMIT 20`, device)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.DeviceCommand{}
	for rows.Next() {
		c, e := scanCommand(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}
