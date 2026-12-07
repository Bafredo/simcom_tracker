package database

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var ErrActivationProof = errors.New("invalid or unavailable activation proof")

func activationReadError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrActivationProof
	}
	return err
}

func activationProofValid(token, code, hash string) bool {
	if code == "" {
		return len(token) >= 32
	}
	return len(code) == 6 && strings.Trim(code, "0123456789") == "" && subtle.ConstantTimeCompare([]byte(hash), []byte(hashToken(code))) == 1
}

// CompleteActivation commits proof consumption, status and optional credentials together.
// Code-only clients identify the account by email; guessing is bounded by the challenge attempts.
func (m *MemoryStorage) CompleteActivation(token, code, email, passwordHash string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token == "" {
		u := m.users[strings.ToLower(strings.TrimSpace(email))]
		if u == nil || code == "" {
			return "", ErrActivationProof
		}
		var latest time.Time
		for key, o := range m.otps {
			if o.UserID != nil && *o.UserID == u.ID && o.Purpose == "ACCOUNT_ACTIVATION" && o.CreatedAt.After(latest) {
				token = key
				latest = o.CreatedAt
			}
		}
	}
	o := m.otps[token]
	if o == nil || o.Purpose != "ACCOUNT_ACTIVATION" || o.Consumed || o.Attempts >= o.MaxAttempts || time.Now().After(o.ExpiresAt) || o.UserID == nil {
		return "", ErrActivationProof
	}
	u := m.userByID[*o.UserID]
	if u == nil || u.Disabled || u.IsActive || u.AuthVersion != o.AuthVersion {
		return "", ErrActivationProof
	}
	o.Attempts++
	if !activationProofValid(token, code, o.OTPCodeHash) {
		return "", ErrActivationProof
	}
	u.IsActive = true
	u.AuthVersion++
	u.UpdatedAt = time.Now()
	if passwordHash != "" {
		u.PasswordHash = passwordHash
	}
	for _, other := range m.otps {
		if other.UserID != nil && *other.UserID == u.ID {
			other.Consumed = true
		}
	}
	for _, session := range m.sessions {
		if session.UserID == u.ID {
			session.Revoked = true
		}
	}
	return u.ID, nil
}

func (p *PostgresStorage) CompleteActivation(token, code, email, passwordHash string) (string, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if token == "" {
		if code == "" || email == "" {
			return "", ErrActivationProof
		}
		e = tx.QueryRow(`SELECT o.pre_auth_token FROM otp_verifications o JOIN users u ON u.id=o.user_id WHERE LOWER(u.email)=LOWER($1) AND o.purpose='ACCOUNT_ACTIVATION' ORDER BY o.created_at DESC,o.id DESC LIMIT 1`, strings.TrimSpace(email)).Scan(&token)
		if e != nil {
			return "", activationReadError(e)
		}
	}
	// Lock the user first, matching credential resets, then the challenge.
	var userID string
	e = tx.QueryRow(`SELECT u.id FROM users u JOIN otp_verifications o ON o.user_id=u.id WHERE o.pre_auth_token=$1 AND NOT u.disabled AND NOT u.is_active FOR UPDATE OF u`, token).Scan(&userID)
	if e != nil {
		return "", activationReadError(e)
	}
	var id, version, currentVersion int64
	var hash, purpose string
	var consumed bool
	var attempts, max int
	var expires time.Time
	e = tx.QueryRow(`SELECT o.id,o.otp_code_hash,o.purpose,o.consumed,o.attempts,o.max_attempts,o.expires_at,o.auth_version,u.auth_version FROM otp_verifications o JOIN users u ON u.id=o.user_id WHERE o.pre_auth_token=$1 FOR UPDATE OF o`, token).Scan(&id, &hash, &purpose, &consumed, &attempts, &max, &expires, &version, &currentVersion)
	if e != nil {
		return "", activationReadError(e)
	}
	if purpose != "ACCOUNT_ACTIVATION" || consumed || attempts >= max || time.Now().After(expires) || version != currentVersion {
		return "", ErrActivationProof
	}
	if _, e = tx.Exec(`UPDATE otp_verifications SET attempts=attempts+1 WHERE id=$1`, id); e != nil {
		return "", e
	}
	if !activationProofValid(token, code, hash) {
		if e = tx.Commit(); e != nil {
			return "", e
		}
		return "", ErrActivationProof
	}
	if _, e = tx.Exec(`UPDATE users SET is_active=true,password_hash=CASE WHEN $2='' THEN password_hash ELSE $2 END,auth_version=auth_version+1,updated_at=NOW() WHERE id=$1`, userID, passwordHash); e != nil {
		return "", e
	}
	if _, e = tx.Exec(`UPDATE otp_verifications SET consumed=true WHERE user_id=$1`, userID); e != nil {
		return "", e
	}
	if _, e = tx.Exec(`UPDATE sessions SET revoked=true WHERE user_id=$1`, userID); e != nil {
		return "", e
	}
	if e = tx.Commit(); e != nil {
		return "", e
	}
	return userID, nil
}
