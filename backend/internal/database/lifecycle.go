package database

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"simcomtrack/backend/internal/models"
	"strings"
	"time"
)

type Session struct {
	AuthVersion int64     `json:"-"`
	ID          string    `json:"id"`
	UserID      string    `json:"-"`
	RefreshHash string    `json:"-"`
	DeviceName  string    `json:"deviceName"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
	Revoked     bool      `json:"revoked"`
}
type pairingCode struct {
	Hash    string
	Expires time.Time
}

func hashToken(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func checked(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, e := result.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return fmt.Errorf("record not found or changed")
	}
	return nil
}
func (m *MemoryStorage) CreateSession(s *Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user, ok := m.userByID[s.UserID]; !ok || user.AuthVersion != s.AuthVersion {
		return fmt.Errorf("user not found")
	}
	copy := *s
	m.sessions[s.ID] = &copy
	return nil
}
func (m *MemoryStorage) GetSession(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok || m.userByID[s.UserID] == nil || m.userByID[s.UserID].AuthVersion != s.AuthVersion || s.Revoked || time.Now().After(s.ExpiresAt) {
		return nil, fmt.Errorf("session expired")
	}
	copy := *s
	return &copy, nil
}
func (m *MemoryStorage) ValidateSession(sessionID, userID string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[sessionID]
	if !ok || s.UserID != userID || s.Revoked || time.Now().After(s.ExpiresAt) {
		return "", false, nil
	}
	u := m.userByID[userID]
	if u == nil || u.Disabled || !u.IsActive || u.AuthVersion != s.AuthVersion {
		return "", false, nil
	}
	return u.Role, true, nil
}
func (m *MemoryStorage) RotateRefresh(old, next string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if m.userByID[s.UserID] != nil && m.userByID[s.UserID].AuthVersion == s.AuthVersion && !s.Revoked && time.Now().Before(s.ExpiresAt) && s.RefreshHash == hashToken(old) {
			s.RefreshHash = hashToken(next)
			copy := *s
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("invalid refresh credential")
}
func (m *MemoryStorage) ListSessions(user string) ([]Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Session{}
	for _, s := range m.sessions {
		if s.UserID == user && m.userByID[user] != nil && m.userByID[user].AuthVersion == s.AuthVersion && !s.Revoked && time.Now().Before(s.ExpiresAt) {
			out = append(out, *s)
		}
	}
	return out, nil
}
func (m *MemoryStorage) RevokeSession(user, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok || s.UserID != user {
		return fmt.Errorf("session not found")
	}
	s.Revoked = true
	return nil
}
func (m *MemoryStorage) RevokeAllSessions(user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var u *models.User
	for _, candidate := range m.users {
		if candidate.ID == user {
			u = candidate
			break
		}
	}
	if u == nil {
		return fmt.Errorf("user not found")
	}
	u.AuthVersion++
	for _, otp := range m.otps {
		if otp.UserID != nil && *otp.UserID == user {
			otp.Consumed = true
		}
	}
	for _, s := range m.sessions {
		if s.UserID == user {
			s.Revoked = true
		}
	}
	return nil
}
func scanSession(row interface{ Scan(...interface{}) error }) (*Session, error) {
	s := &Session{}
	e := row.Scan(&s.ID, &s.UserID, &s.RefreshHash, &s.DeviceName, &s.CreatedAt, &s.ExpiresAt, &s.Revoked, &s.AuthVersion)
	return s, e
}

const sessionFields = "id,user_id,refresh_hash,device_name,created_at,expires_at,revoked,auth_version"

func (p *PostgresStorage) CreateSession(s *Session) error {
	return checked(p.db.Exec(`INSERT INTO sessions(id,user_id,refresh_hash,device_name,created_at,expires_at,auth_version) SELECT $1,id,$3,$4,$5,$6,$7 FROM users WHERE id=$2 AND auth_version=$7 FOR SHARE`, s.ID, s.UserID, s.RefreshHash, s.DeviceName, s.CreatedAt, s.ExpiresAt, s.AuthVersion))
}
func (p *PostgresStorage) GetSession(id string) (*Session, error) {
	return scanSession(p.db.QueryRow(`SELECT `+sessionFields+` FROM sessions WHERE id=$1 AND NOT revoked AND expires_at>NOW() AND auth_version=(SELECT auth_version FROM users WHERE id=sessions.user_id)`, id))
}
func (p *PostgresStorage) ValidateSession(sessionID, userID string) (string, bool, error) {
	var role string
	var disabled, isActive bool
	var userVer, sessVer int64
	e := p.db.QueryRow(
		`SELECT u.role,u.disabled,u.is_active,u.auth_version,s.auth_version FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.id=$1 AND s.user_id::text=$2 AND NOT s.revoked AND s.expires_at>NOW()`,
		sessionID, userID,
	).Scan(&role, &disabled, &isActive, &userVer, &sessVer)
	if e != nil {
		if e == sql.ErrNoRows {
			return "", false, nil
		}
		return "", false, e
	}
	if disabled || !isActive || userVer != sessVer {
		return "", false, nil
	}
	return role, true, nil
}
func (p *PostgresStorage) RotateRefresh(old, next string) (*Session, error) {
	return scanSession(p.db.QueryRow(`UPDATE sessions SET refresh_hash=$2 WHERE refresh_hash=$1 AND NOT revoked AND expires_at>NOW() AND auth_version=(SELECT auth_version FROM users WHERE id=sessions.user_id) RETURNING `+sessionFields, hashToken(old), hashToken(next)))
}
func (p *PostgresStorage) ListSessions(user string) ([]Session, error) {
	rows, e := p.db.Query(`SELECT `+sessionFields+` FROM sessions WHERE user_id=$1 AND NOT revoked AND expires_at>NOW() AND auth_version=(SELECT auth_version FROM users WHERE id=$1) ORDER BY created_at DESC`, user)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		s, e := scanSession(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}
func (p *PostgresStorage) RevokeSession(user, id string) error {
	return checked(p.db.Exec(`UPDATE sessions SET revoked=true WHERE user_id=$1 AND id=$2`, user, id))
}
func (p *PostgresStorage) RevokeAllSessions(user string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = checked(tx.Exec(`UPDATE users SET auth_version=auth_version+1 WHERE id=$1`, user)); e != nil {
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

func (m *MemoryStorage) IssuePairing(id, code string, expires time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok || d.OwnerID != nil {
		return fmt.Errorf("only unassigned devices can be paired")
	}
	m.pairing[id] = pairingCode{hashToken(code), expires}
	return nil
}
func (m *MemoryStorage) ClaimPairing(id, code, user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	p, exists := m.pairing[id]
	if !ok || !exists || d.OwnerID != nil || time.Now().After(p.Expires) || subtle.ConstantTimeCompare([]byte(p.Hash), []byte(hashToken(code))) != 1 {
		return fmt.Errorf("invalid or expired pairing code")
	}
	if _, ok := m.userByID[user]; !ok {
		return fmt.Errorf("user not found")
	}
	d.OwnerID = &user
	d.Status = "ACTIVE"
	d.Locked = false
	d.UpdatedAt = time.Now()
	m.ownedSince[id] = d.UpdatedAt
	delete(m.pairing, id)
	return nil
}
func (p *PostgresStorage) IssuePairing(id, code string, expires time.Time) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var owner sql.NullString
	if e = tx.QueryRow(`SELECT owner_id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&owner); e != nil {
		return e
	}
	if owner.Valid {
		return fmt.Errorf("only unassigned devices can be paired")
	}
	_, e = tx.Exec(`INSERT INTO pairing_codes(device_id,code_hash,expires_at)VALUES($1,$2,$3)ON CONFLICT(device_id)DO UPDATE SET code_hash=$2,expires_at=$3`, id, hashToken(code), expires)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (p *PostgresStorage) ClaimPairing(id, code, user string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var owner sql.NullString
	if e = tx.QueryRow(`SELECT owner_id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&owner); e != nil {
		return e
	}
	if owner.Valid {
		return fmt.Errorf("device already assigned")
	}
	if e = checked(tx.Exec(`DELETE FROM pairing_codes WHERE device_id=$1 AND code_hash=$2 AND expires_at>NOW()`, id, hashToken(code))); e != nil {
		return fmt.Errorf("invalid or expired pairing code")
	}
	if e = changeOwner(tx, id, &user, "ACTIVE"); e != nil {
		return e
	}
	return tx.Commit()
}
func changeOwner(tx *sql.Tx, id string, user *string, status string) error {
	if e := checked(tx.Exec(`UPDATE devices SET owner_id=$2,status=$3,locked=false,owned_since=CASE WHEN $2::uuid IS NULL THEN NULL ELSE NOW() END,updated_at=NOW() WHERE id=$1`, id, user, status)); e != nil {
		return e
	}
	if _, e := tx.Exec(`UPDATE ownership_intervals SET ended_at=NOW() WHERE device_id=$1 AND ended_at IS NULL`, id); e != nil {
		return e
	}
	if user != nil {
		if _, e := tx.Exec(`INSERT INTO ownership_intervals(device_id,user_id,started_at)VALUES($1,$2,NOW())`, id, *user); e != nil {
			return e
		}
	}
	if _, e := tx.Exec(`DELETE FROM pairing_codes WHERE device_id=$1`, id); e != nil {
		return e
	}
	_, e := tx.Exec(`UPDATE device_transfers SET status='CANCELLED' WHERE device_id=$1 AND status='PENDING'`, id)
	return e
}
func (m *MemoryStorage) assign(id, user string, admin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok {
		return fmt.Errorf("device not found")
	}
	if d.OwnerID != nil && *d.OwnerID == user {
		return nil
	}
	if !admin && d.OwnerID != nil && *d.OwnerID != user {
		return fmt.Errorf("device already assigned")
	}
	if _, ok := m.userByID[user]; !ok {
		return fmt.Errorf("user not found")
	}
	d.OwnerID = &user
	d.Status = "ACTIVE"
	d.Locked = false
	d.UpdatedAt = time.Now()
	m.ownedSince[id] = d.UpdatedAt
	delete(m.pairing, id)
	for _, t := range m.transfers {
		if t.DeviceID == id && t.Status == "PENDING" {
			t.Status = "CANCELLED"
		}
	}
	return nil
}
func (p *PostgresStorage) assign(id, user string, admin bool) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var owner sql.NullString
	if e = tx.QueryRow(`SELECT owner_id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&owner); e != nil {
		return e
	}
	if owner.Valid && owner.String == user {
		return tx.Commit()
	}
	if !admin && owner.Valid && owner.String != user {
		return fmt.Errorf("device already assigned")
	}
	if e = changeOwner(tx, id, &user, "ACTIVE"); e != nil {
		return e
	}
	return tx.Commit()
}
func (m *MemoryStorage) AssignDevice(id, user string) error   { return m.assign(id, user, true) }
func (p *PostgresStorage) AssignDevice(id, user string) error { return p.assign(id, user, true) }
func (m *MemoryStorage) UpdateDeviceOwner(id string, user *string, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok {
		return fmt.Errorf("device not found")
	}
	d.OwnerID = user
	d.Status = status
	d.Locked = false
	d.UpdatedAt = time.Now()
	delete(m.ownedSince, id)
	if user != nil {
		m.ownedSince[id] = d.UpdatedAt
	}
	delete(m.pairing, id)
	for _, t := range m.transfers {
		if t.DeviceID == id && t.Status == "PENDING" {
			t.Status = "CANCELLED"
		}
	}
	return nil
}
func (p *PostgresStorage) UpdateDeviceOwner(id string, user *string, status string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var locked string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&locked); e != nil {
		return e
	}
	if e = changeOwner(tx, id, user, status); e != nil {
		return e
	}
	return tx.Commit()
}
func (m *MemoryStorage) CancelTransfers(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.transfers {
		if t.DeviceID == id && t.Status == "PENDING" {
			t.Status = "CANCELLED"
		}
	}
	return nil
}
func (p *PostgresStorage) CancelTransfers(id string) error {
	_, e := p.db.Exec(`UPDATE device_transfers SET status='CANCELLED' WHERE device_id=$1 AND status='PENDING'`, id)
	return e
}
func (m *MemoryStorage) OwnedSince(id string) (*time.Time, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.ownedSince[id]
	if !ok {
		return nil, nil
	}
	return &t, nil
}
func (p *PostgresStorage) OwnedSince(id string) (*time.Time, error) {
	var t sql.NullTime
	e := p.db.QueryRow(`SELECT owned_since FROM devices WHERE id=$1`, id).Scan(&t)
	if !t.Valid {
		return nil, e
	}
	return &t.Time, e
}
func (m *MemoryStorage) ConsumeOTP(token, code, purpose string) (bool, *models.OTPVerification, error) {
	return m.consumeOTP(token, code, purpose)
}

func (m *MemoryStorage) consumeOTP(token, code, purpose string) (bool, *models.OTPVerification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.otps[token]
	if !ok || o.Purpose != purpose || o.Consumed || time.Now().After(o.ExpiresAt) || o.Attempts >= o.MaxAttempts {
		return false, nil, fmt.Errorf("invalid or expired verification")
	}
	if o.UserID == nil || m.userByID[*o.UserID] == nil || m.userByID[*o.UserID].Disabled || m.userByID[*o.UserID].AuthVersion != o.AuthVersion {
		return false, nil, fmt.Errorf("verification session changed")
	}
	o.Attempts++
	valid := (purpose == "ACCOUNT_ACTIVATION" && code == "" && len(token) >= 32) || (len(code) == 6 && strings.Trim(code, "0123456789") == "" && subtle.ConstantTimeCompare([]byte(o.OTPCodeHash), []byte(hashToken(code))) == 1)
	if !valid {
		return false, nil, fmt.Errorf("invalid verification code")
	}
	o.Consumed = true
	copy := *o
	return true, &copy, nil
}
func (p *PostgresStorage) ConsumeOTP(token, code, purpose string) (bool, *models.OTPVerification, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return false, nil, e
	}
	defer tx.Rollback()
	o := &models.OTPVerification{}
	e = tx.QueryRow(`SELECT id,user_id,phone_number,otp_code_hash,purpose,pre_auth_token,attempts,max_attempts,consumed,expires_at,created_at,auth_version FROM otp_verifications WHERE pre_auth_token=$1 FOR UPDATE`, token).Scan(&o.ID, &o.UserID, &o.PhoneNumber, &o.OTPCodeHash, &o.Purpose, &o.PreAuthToken, &o.Attempts, &o.MaxAttempts, &o.Consumed, &o.ExpiresAt, &o.CreatedAt, &o.AuthVersion)
	if e != nil {
		return false, nil, e
	}
	if o.Purpose != purpose || o.Consumed || time.Now().After(o.ExpiresAt) || o.Attempts >= o.MaxAttempts {
		return false, nil, fmt.Errorf("invalid or expired verification")
	}
	var version int64
	if o.UserID == nil {
		return false, nil, fmt.Errorf("invalid verification")
	}
	if e = tx.QueryRow(`SELECT auth_version FROM users WHERE id=$1 AND NOT disabled`, *o.UserID).Scan(&version); e != nil || version != o.AuthVersion {
		return false, nil, fmt.Errorf("verification session changed")
	}
	valid := (purpose == "ACCOUNT_ACTIVATION" && code == "" && len(token) >= 32) || (len(code) == 6 && strings.Trim(code, "0123456789") == "" && subtle.ConstantTimeCompare([]byte(o.OTPCodeHash), []byte(hashToken(code))) == 1)
	if _, e = tx.Exec(`UPDATE otp_verifications SET attempts=attempts+1,consumed=$2 WHERE id=$1`, o.ID, valid); e != nil {
		return false, nil, e
	}
	if e = tx.Commit(); e != nil {
		return false, nil, e
	}
	if !valid {
		return false, nil, fmt.Errorf("invalid verification code")
	}
	o.Consumed = true
	return true, o, nil
}
func (m *MemoryStorage) InvalidateOTP(token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o, ok := m.otps[token]; ok {
		o.Consumed = true
	}
	return nil
}
func (p *PostgresStorage) InvalidateOTP(token string) error {
	_, e := p.db.Exec(`UPDATE otp_verifications SET consumed=true WHERE pre_auth_token=$1`, token)
	return e
}

func (m *MemoryStorage) GetOTPsForTesting() map[string]*models.OTPVerification {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]*models.OTPVerification, len(m.otps))
	for k, v := range m.otps {
		c := *v
		out[k] = &c
	}
	return out
}
