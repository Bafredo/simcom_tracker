package database

import (
	"database/sql"
	"fmt"
	"simcomtrack/backend/internal/models"
	"strings"
	"time"
)

// AdminDeviceUpdate distinguishes omitted metadata from deliberate clearing.
type AdminDeviceUpdate struct {
	Name           *string `json:"name"`
	LaptopModel    *string `json:"laptopModel"`
	AssetTag       *string `json:"assetTag"`
	Status         string  `json:"status"`
	AssignedUserID string  `json:"assignedUserId"`
}

func (v *AdminDeviceUpdate) Validate() error {
	for _, field := range []*string{v.Name, v.LaptopModel, v.AssetTag} {
		if field != nil {
			*field = strings.TrimSpace(*field)
			if len(*field) > 100 {
				return fmt.Errorf("metadata must be at most 100 bytes")
			}
		}
	}
	if v.Name != nil && *v.Name == "" {
		return fmt.Errorf("device name is required")
	}
	v.Status = strings.ToUpper(strings.TrimSpace(v.Status))
	v.AssignedUserID = strings.TrimSpace(v.AssignedUserID)
	switch v.Status {
	case "", "ACTIVE", "UNASSIGNED", "MAINTENANCE", "LOST_STOLEN":
	default:
		return fmt.Errorf("invalid asset status")
	}
	return nil
}
func ownerAndStatus(d *models.Device, v AdminDeviceUpdate) (*string, string) {
	owner := d.OwnerID
	status := d.Status
	if v.Status != "" {
		status = v.Status
	}
	switch v.AssignedUserID {
	case "none":
		owner = nil
		status = "UNASSIGNED"
	case "":
		if v.Status == "UNASSIGNED" {
			owner = nil
		}
	default:
		owner = &v.AssignedUserID
		if status == "UNASSIGNED" {
			status = "ACTIVE"
		}
	}
	return owner, status
}
func sameOwner(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
func (m *MemoryStorage) changeOwnerLocked(d *models.Device, owner *string, status string) {
	d.OwnerID = owner
	d.Status = status
	d.Locked = false
	d.UpdatedAt = time.Now()
	delete(m.ownedSince, d.ID)
	if owner != nil {
		m.ownedSince[d.ID] = d.UpdatedAt
	}
	delete(m.pairing, d.ID)
	for _, t := range m.transfers {
		if t.DeviceID == d.ID && t.Status == "PENDING" {
			t.Status = "CANCELLED"
		}
	}
}
func (m *MemoryStorage) UpdateAdminDevice(id string, v AdminDeviceUpdate) (*models.Device, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.devByID[id]
	if !ok {
		return nil, sql.ErrNoRows
	}
	owner, status := ownerAndStatus(d, v)
	if owner != nil {
		if _, ok := m.userByID[*owner]; !ok {
			return nil, fmt.Errorf("assigned user does not exist")
		}
	}
	if !sameOwner(d.OwnerID, owner) {
		m.changeOwnerLocked(d, owner, status)
	}
	if v.Name != nil {
		d.Name = *v.Name
	}
	if v.LaptopModel != nil {
		d.LaptopModel = *v.LaptopModel
	}
	if v.AssetTag != nil {
		d.AssetTag = *v.AssetTag
	}
	d.Status = status
	d.UpdatedAt = time.Now()
	copy := *d
	m.populateOwnerInfo(&copy)
	return &copy, nil
}
func (p *PostgresStorage) UpdateAdminDevice(id string, v AdminDeviceUpdate) (*models.Device, error) {
	if e := v.Validate(); e != nil {
		return nil, e
	}
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var current string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 FOR UPDATE`, id).Scan(&current); e != nil {
		return nil, e
	}
	d, e := getDeviceSQL(tx, id)
	if e != nil {
		return nil, e
	}
	owner, status := ownerAndStatus(d, v)
	if owner != nil {
		var user string
		if e = tx.QueryRow(`SELECT id FROM users WHERE id=$1 FOR KEY SHARE`, *owner).Scan(&user); e != nil {
			return nil, fmt.Errorf("assigned user does not exist")
		}
	}
	if !sameOwner(d.OwnerID, owner) {
		if e = changeOwner(tx, id, owner, status); e != nil {
			return nil, e
		}
	}
	if _, e = tx.Exec(`UPDATE devices SET name=COALESCE($2,name),laptop_model=COALESCE($3,laptop_model),asset_tag=COALESCE($4,asset_tag),status=$5,updated_at=NOW() WHERE id=$1`, id, v.Name, v.LaptopModel, v.AssetTag, status); e != nil {
		return nil, e
	}
	result, e := getDeviceSQL(tx, id)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return result, nil
}
