package database

import (
	"fmt"
	"simcomtrack/backend/internal/models"
	"time"
)

func (m *MemoryStorage) UpdateAuthorized(id, user, role string, name, model, tag *string, status string) (*models.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok || role != "admin" && (d.OwnerID == nil || *d.OwnerID != user) {
		return nil, fmt.Errorf("device access changed")
	}
	if status == "UNASSIGNED" && d.OwnerID != nil {
		return nil, fmt.Errorf("remove ownership first")
	}
	if name != nil {
		d.Name = *name
	}
	if model != nil {
		d.LaptopModel = *model
	}
	if tag != nil {
		d.AssetTag = *tag
	}
	if status != "" {
		d.Status = status
	}
	d.UpdatedAt = time.Now()
	copy := *d
	m.populateOwnerInfo(&copy)
	return &copy, nil
}
func (p *PostgresStorage) UpdateAuthorized(id, user, role string, name, model, tag *string, status string) (*models.Device, error) {
	e := checked(p.db.Exec(`UPDATE devices SET name=COALESCE($4::text,name),laptop_model=COALESCE($5::text,laptop_model),asset_tag=COALESCE($6::text,asset_tag),status=COALESCE(NULLIF($7,''),status),updated_at=NOW() WHERE id=$1 AND ($3='admin' OR owner_id::text=$2) AND ($7<>'UNASSIGNED' OR owner_id IS NULL)`, id, user, role, name, model, tag, status))
	if e != nil {
		return nil, e
	}
	return p.GetDeviceByID(id)
}
func (m *MemoryStorage) DetachAuthorized(id, user, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok || role != "admin" && (d.OwnerID == nil || *d.OwnerID != user) {
		return fmt.Errorf("device access changed")
	}
	d.OwnerID = nil
	d.Status = "UNASSIGNED"
	d.Locked = false
	d.UpdatedAt = time.Now()
	delete(m.ownedSince, id)
	delete(m.pairing, id)
	for _, t := range m.transfers {
		if t.DeviceID == id && t.Status == "PENDING" {
			t.Status = "CANCELLED"
		}
	}
	return nil
}
func (p *PostgresStorage) DetachAuthorized(id, user, role string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var locked string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 AND ($3='admin' OR owner_id::text=$2) FOR UPDATE`, id, user, role).Scan(&locked); e != nil {
		return e
	}
	if e = changeOwner(tx, id, nil, "UNASSIGNED"); e != nil {
		return e
	}
	return tx.Commit()
}
func (m *MemoryStorage) MarkPhoneVerified(user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[user]
	if !ok {
		return fmt.Errorf("user not found")
	}
	u.PhoneVerified = true
	return nil
}
func (p *PostgresStorage) MarkPhoneVerified(user string) error {
	return checked(p.db.Exec(`UPDATE users SET phone_verified=true WHERE id=$1`, user))
}
func (m *MemoryStorage) ResetCredentials(user, password string) error {
	return m.resetCredentials(user, password, nil)
}
func (m *MemoryStorage) ResetCredentialsWithProof(user, password string, version int64) error {
	return m.resetCredentials(user, password, &version)
}
func (m *MemoryStorage) resetCredentials(user, password string, version *int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[user]
	if !ok {
		return fmt.Errorf("user not found")
	}
	if u.Disabled {
		return fmt.Errorf("account disabled")
	}
	if version != nil && u.AuthVersion != *version {
		return fmt.Errorf("credentials changed; request a new recovery code")
	}
	u.AuthVersion++
	u.PasswordHash = password
	for _, s := range m.sessions {
		if s.UserID == user {
			s.Revoked = true
		}
	}
	for _, o := range m.otps {
		if o.UserID != nil && *o.UserID == user {
			o.Consumed = true
		}
	}
	return nil
}
func (p *PostgresStorage) ResetCredentials(user, password string) error {
	return p.resetCredentials(user, password, nil)
}
func (p *PostgresStorage) ResetCredentialsWithProof(user, password string, version int64) error {
	return p.resetCredentials(user, password, &version)
}
func (p *PostgresStorage) resetCredentials(user, password string, version *int64) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = checked(tx.Exec(`UPDATE users SET password_hash=$2,auth_version=auth_version+1,updated_at=NOW() WHERE id=$1 AND NOT disabled AND ($3::bigint IS NULL OR auth_version=$3)`, user, password, version)); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE sessions SET revoked=true WHERE user_id=$1`, user); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE otp_verifications SET consumed=true WHERE user_id=$1`, user); e != nil {
		return e
	}
	return tx.Commit()
}

func (m *MemoryStorage) CancelTransferAuthorized(id, user, role string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok || role != "admin" && (d.OwnerID == nil || *d.OwnerID != user) {
		return fmt.Errorf("device access changed")
	}
	for _, transfer := range m.transfers {
		if transfer.DeviceID == id && transfer.Status == "PENDING" {
			transfer.Status = "CANCELLED"
		}
	}
	return nil
}
func (p *PostgresStorage) CancelTransferAuthorized(id, user, role string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var device string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 AND ($3='admin' OR owner_id::text=$2) FOR UPDATE`, id, user, role).Scan(&device); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE device_transfers SET status='CANCELLED' WHERE device_id=$1 AND status='PENDING'`, id); e != nil {
		return e
	}
	return tx.Commit()
}
func (m *MemoryStorage) EnrollInventory(uuid, serial, name, model, tag, secret, owner, code string, expires time.Time) (*models.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, e := m.createDeviceLocked(uuid, serial, name, model, tag, secret, owner)
	if e != nil {
		return nil, e
	}
	if owner == "" {
		m.pairing[d.ID] = pairingCode{Hash: hashToken(code), Expires: expires}
	}
	return d, nil
}
func (p *PostgresStorage) EnrollInventory(uuid, serial, name, model, tag, secret, owner, code string, expires time.Time) (*models.Device, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	d, e := createDeviceSQL(tx, uuid, serial, name, model, tag, secret, owner)
	if e != nil {
		return nil, e
	}
	if owner == "" {
		_, e = tx.Exec(`INSERT INTO pairing_codes(device_id,code_hash,expires_at)VALUES($1,$2,$3)`, d.ID, hashToken(code), expires)
	} else {
		_, e = tx.Exec(`INSERT INTO ownership_intervals(device_id,user_id,started_at)SELECT id,owner_id,owned_since FROM devices WHERE id=$1`, d.ID)
	}
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return d, nil
}

func (m *MemoryStorage) MarkPhoneVerifiedWithProof(user, phone string, version int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[user]
	if !ok || u.PhoneNumber != phone || u.AuthVersion != version {
		return fmt.Errorf("verification changed")
	}
	u.PhoneVerified = true
	return nil
}
func (p *PostgresStorage) MarkPhoneVerifiedWithProof(user, phone string, version int64) error {
	return checked(p.db.Exec(`UPDATE users SET phone_verified=true WHERE id=$1 AND phone_number=$2 AND auth_version=$3`, user, phone, version))
}
