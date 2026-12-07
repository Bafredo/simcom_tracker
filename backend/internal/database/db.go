package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/models"
)

type Storage interface {
	BeginAudit(models.AuditEvent) error
	FinishAudit(string, int) error
	AuditPage(time.Time, int) ([]models.AuditEvent, error)
	Maintain(time.Time, time.Time) error
	DeviceSnapshots(string, bool) ([]models.DeviceSnapshot, error)
	HistoryPage(string, time.Time, time.Time, time.Time, int64, int, *time.Time) ([]models.Location, error)
	SetLockCapability(string, bool) error
	LockCapability(string) (bool, error)
	QueueLock(string, string, string, string, bool) (*models.DeviceCommand, error)
	PendingCommands() ([]models.DeviceCommand, error)
	MarkCommandSent(string, bool) error
	AcknowledgeCommand(string, string, string, *bool) (*models.DeviceCommand, error)
	ListDeviceCommands(string) ([]models.DeviceCommand, error)
	ResetCredentialsWithProof(string, string, int64) error
	MarkPhoneVerifiedWithProof(string, string, int64) error
	UpdateAdminDevice(string, AdminDeviceUpdate) (*models.Device, error)
	EnrollInventory(string, string, string, string, string, string, string, string, time.Time) (*models.Device, error)
	CancelTransferAuthorized(string, string, string) error
	UpdateAuthorized(string, string, string, *string, *string, *string, string) (*models.Device, error)
	DetachAuthorized(string, string, string) error
	MarkPhoneVerified(string) error
	ResetCredentials(string, string) error
	SaveHeartbeat(*models.Location) error
	GetHeartbeat(string) (*models.Location, error)
	Ready() error
	Close() error
	CreateSession(*Session) error
	GetSession(string) (*Session, error)
	ValidateSession(sessionID, userID string) (string, bool, error)
	RotateRefresh(string, string) (*Session, error)
	ListSessions(string) ([]Session, error)
	RevokeSession(string, string) error
	RevokeAllSessions(string) error
	IssuePairing(string, string, time.Time) error
	ClaimPairing(string, string, string) error
	CancelTransfers(string) error
	OwnedSince(string) (*time.Time, error)
	AssignDevice(string, string) error
	ConsumeOTP(string, string, string) (bool, *models.OTPVerification, error)
	InvalidateOTP(string) error

	// User ops
	CreateUser(email, passwordHash, fullName, role string) (*models.User, error)
	CreateUserWithPhone(email, passwordHash, fullName, role, phone string) (*models.User, error)
	GetUserByEmail(email string) (*models.User, error)
	GetUserByID(id string) (*models.User, error)
	GetUserByPhone(phone string) (*models.User, error)
	GetUserByGoogleID(googleID string) (*models.User, error)
	CreateGoogleUser(email, fullName, googleID string) (*models.User, error)
	UpdateUserSession(userID, sessionID, fingerprint string) error
	UpdateUserPassword(userID, newPasswordHash string) error
	SetUserPIN(userID, pinHash string) error
	ListUsers() ([]models.User, error)
	UpdateUser(id, fullName, email, phone, role string, active ...bool) (*models.User, error)
	DeleteUser(id string) error
	ActivateUser(id string) error
	CompleteActivation(token, code, email, passwordHash string) (string, error)
	SetUserActive(id string, active bool) error

	// User Known Devices (Fingerprints)
	IsDeviceTrusted(userID, fingerprint string) (bool, error)
	SaveUserDevice(userID, fingerprint, deviceName, platform, osVersion string, isTrusted bool) error

	// OTP ops (SMS MFA, Password Reset)
	CreateOTP(userID *string, phone, otpCode, purpose, preAuthToken string, ttlMinutes int, expected ...int64) (*models.OTPVerification, error)
	GetOTPByPreAuthToken(preAuthToken string) (*models.OTPVerification, error)
	VerifyAndConsumeOTP(preAuthToken, otpCode string) (bool, *models.OTPVerification, error)

	// Device (Laptop Tracker) ops
	GetAllDevices() ([]models.Device, error)
	GetDevicesByOwner(ownerID string) ([]models.Device, error)
	GetDeviceByUUID(uuid string) (*models.Device, error)
	GetDeviceByID(id string) (*models.Device, error)
	GetDeviceByIdentifier(identifier string) (*models.Device, error)
	CreateDevice(uuid, serial, name, laptopModel, assetTag, secret, ownerID string) (*models.Device, error)
	UpdateDevice(id, name, laptopModel, assetTag, status string) (*models.Device, error)
	DeleteDevice(id string) error

	// Binding ops
	BindDevice(id, userID string) error
	UnbindDevice(id string) error
	UpdateDeviceLock(id string, locked bool) error
	UpdateDeviceOwner(id string, newOwnerID *string, status string) error

	// Location ops
	SaveLocation(loc *models.Location) error
	GetLatestLocation(deviceID string) (*models.Location, error)
	GetLocationHistory(deviceID string, from, to time.Time) ([]models.Location, error)
	DeleteDeviceLocations(deviceID string) error

	// Transfer ops
	CreateTransfer(deviceID, oldOwnerID, token string, durationMinutes int) (*models.DeviceTransfer, error)
	GetTransferByToken(token string) (*models.DeviceTransfer, error)
	CompleteTransfer(transferID, newOwnerID string) error
}

// PostgresStorage connects to PostGIS
type PostgresStorage struct {
	db *sql.DB
}

// MemoryStorage acts as fallback store for zero-dependency execution
type MemoryStorage struct {
	nextLocationID   int64
	audits           map[string]models.AuditEvent
	lockCapabilities map[string]bool
	commands         map[string]*models.DeviceCommand
	heartbeats       map[string]models.Location
	sessions         map[string]*Session
	pairing          map[string]pairingCode
	ownedSince       map[string]time.Time
	mu               sync.RWMutex
	users            map[string]*models.User                  // email -> user
	userByID         map[string]*models.User                  // id -> user
	userDevices      map[string]map[string]*models.UserDevice // userID -> (fingerprint -> UserDevice)
	otps             map[string]*models.OTPVerification       // preAuthToken -> OTPVerification
	devices          map[string]*models.Device                // uuid -> device
	devByID          map[string]*models.Device                // id -> device
	locations        map[string][]models.Location             // deviceID -> locations
	transfers        map[string]*models.DeviceTransfer        // token -> transfer
}

func NewStorage(cfg *config.Config) (Storage, error) {
	if cfg.UseInMemory {
		return NewMemoryStorage(), nil
	}
	db, err := sql.Open("postgres", cfg.GetDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	p := &PostgresStorage{db: db}
	if err = p.Ready(); err != nil {
		db.Close()
		return nil, err
	}
	if err = p.Migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return p, nil
}

func NewMemoryStorage() *MemoryStorage {
	m := &MemoryStorage{audits: make(map[string]models.AuditEvent), lockCapabilities: make(map[string]bool), commands: make(map[string]*models.DeviceCommand),
		sessions: make(map[string]*Session), pairing: make(map[string]pairingCode), ownedSince: make(map[string]time.Time),
		users:       make(map[string]*models.User),
		userByID:    make(map[string]*models.User),
		userDevices: make(map[string]map[string]*models.UserDevice),
		otps:        make(map[string]*models.OTPVerification),
		devices:     make(map[string]*models.Device),
		devByID:     make(map[string]*models.Device),
		locations:   make(map[string][]models.Location),
		transfers:   make(map[string]*models.DeviceTransfer),
	}

	return m
}

// ----------------------------------------------------
// MemoryStorage Implementations
// ----------------------------------------------------

func (m *MemoryStorage) CreateUser(email, passwordHash, fullName, role string) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.users[strings.ToLower(strings.TrimSpace(email))]; exists {
		return nil, fmt.Errorf("user with email %s already exists", email)
	}

	id := fmt.Sprintf("u-%d", time.Now().UnixNano())
	u := &models.User{
		ID:           id,
		Email:        email,
		PasswordHash: passwordHash,
		FullName:     fullName,
		Role:         role,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	m.users[strings.ToLower(strings.TrimSpace(email))] = u
	m.userByID[id] = u
	copy := *u
	return &copy, nil
}

func (m *MemoryStorage) GetUserByEmail(email string) (*models.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	copy := *u
	return &copy, nil
}

func (m *MemoryStorage) GetUserByID(id string) (*models.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.userByID[id]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	copy := *u
	return &copy, nil
}

func (m *MemoryStorage) ListUsers() ([]models.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := []models.User{}
	for _, u := range m.userByID {
		result = append(result, models.User{
			ID:            u.ID,
			Email:         u.Email,
			FullName:      u.FullName,
			Role:          u.Role,
			IsActive:      u.IsActive,
			Disabled:      u.Disabled,
			PhoneNumber:   u.PhoneNumber,
			PhoneVerified: u.PhoneVerified,
			CreatedAt:     u.CreatedAt,
			UpdatedAt:     u.UpdatedAt,
		})
	}
	return result, nil
}

func (m *MemoryStorage) CreateUserWithPhone(email, passwordHash, fullName, role, phone string) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.users[strings.ToLower(strings.TrimSpace(email))]; exists {
		return nil, fmt.Errorf("user with email %s already exists", email)
	}

	id := fmt.Sprintf("u-%d", time.Now().UnixNano())
	u := &models.User{
		ID:           id,
		Email:        email,
		PasswordHash: passwordHash,
		FullName:     fullName,
		Role:         role,
		PhoneNumber:  phone,
		IsActive:     false,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	m.users[strings.ToLower(strings.TrimSpace(email))] = u
	m.userByID[id] = u
	copy := *u
	return &copy, nil
}

// Recovery must never select an arbitrary account when a phone is shared.
func (m *MemoryStorage) GetUserByPhone(phone string) (*models.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var found *models.User
	for _, u := range m.userByID {
		if u.PhoneNumber == phone && phone != "" && u.PhoneVerified && u.IsActive && !u.Disabled {
			if found != nil {
				return nil, fmt.Errorf("ambiguous recovery phone; use email")
			}
			copy := *u
			found = &copy
		}
	}
	if found == nil {
		return nil, fmt.Errorf("no verified recovery account")
	}
	return found, nil
}

func (m *MemoryStorage) GetUserByGoogleID(googleID string) (*models.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.userByID {
		if u.GoogleID != "" && u.GoogleID == googleID {
			copy := *u
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("user not found with google id")
}

func (m *MemoryStorage) CreateGoogleUser(email, fullName, googleID string) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if u, exists := m.users[strings.ToLower(strings.TrimSpace(email))]; exists {
		if u.GoogleID != googleID {
			return nil, fmt.Errorf("account already exists; use its existing sign-in method")
		}
		copy := *u
		return &copy, nil
	}

	id := fmt.Sprintf("u-%d", time.Now().UnixNano())
	u := &models.User{
		ID:        id,
		Email:     email,
		FullName:  fullName,
		Role:      "user",
		GoogleID:  googleID,
		IsActive:  false,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	m.users[strings.ToLower(strings.TrimSpace(email))] = u
	m.userByID[id] = u
	copy := *u
	return &copy, nil
}

func (m *MemoryStorage) ActivateUser(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[id]
	if !ok {
		return fmt.Errorf("user not found")
	}
	if u.Disabled {
		return fmt.Errorf("account disabled")
	}
	u.IsActive = true
	u.AuthVersion++
	u.UpdatedAt = time.Now()
	return nil
}

func (m *MemoryStorage) SetUserActive(id string, active bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[id]
	if !ok {
		return fmt.Errorf("user not found")
	}
	u.IsActive = active
	u.Disabled = !active
	u.AuthVersion++
	u.UpdatedAt = time.Now()
	return nil
}

func (m *MemoryStorage) UpdateUserSession(userID, sessionID, fingerprint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[userID]
	if !ok {
		return fmt.Errorf("user not found")
	}
	u.ActiveSessionID = sessionID
	u.ActiveDeviceFingerprint = fingerprint
	now := time.Now()
	u.LastLoginAt = &now
	u.UpdatedAt = now
	return nil
}

func (m *MemoryStorage) UpdateUserPassword(userID, newPasswordHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[userID]
	if !ok {
		return fmt.Errorf("user not found")
	}
	u.PasswordHash = newPasswordHash
	u.UpdatedAt = time.Now()
	return nil
}

func (m *MemoryStorage) SetUserPIN(userID, pinHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[userID]
	if !ok {
		return fmt.Errorf("user not found")
	}
	u.PinHash = pinHash
	u.HasPin = true
	now := time.Now()
	u.PinSetAt = &now
	u.UpdatedAt = now
	return nil
}

func (m *MemoryStorage) UpdateUser(id, fullName, email, phone, role string, active ...bool) (*models.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[id]
	if !ok {
		return nil, fmt.Errorf("user not found")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if other, exists := m.users[email]; exists && other.ID != id {
		return nil, fmt.Errorf("email is already registered")
	}
	if u.PhoneNumber != phone || u.Role != role || u.Email != email {
		u.AuthVersion++
		if u.PhoneNumber != phone {
			u.PhoneVerified = false
		}
		for _, o := range m.otps {
			if o.UserID != nil && *o.UserID == id {
				o.Consumed = true
			}
		}
	}
	delete(m.users, strings.ToLower(u.Email))
	if len(active) > 0 {
		u.IsActive = active[0]
		u.Disabled = !active[0]
		u.AuthVersion++
	}
	u.FullName = fullName
	u.Email = strings.ToLower(strings.TrimSpace(email))
	u.PhoneNumber = phone
	u.Role = role
	u.UpdatedAt = time.Now()
	m.users[u.Email] = u
	copy := *u
	return &copy, nil
}

func (m *MemoryStorage) DeleteUser(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.userByID[id]
	if !ok {
		return sql.ErrNoRows
	}
	for _, d := range m.devices {
		if d.OwnerID != nil && *d.OwnerID == id {
			m.changeOwnerLocked(d, nil, "UNASSIGNED")
		}
	}
	for key, session := range m.sessions {
		if session.UserID == id {
			delete(m.sessions, key)
		}
	}
	for key, o := range m.otps {
		if o.UserID != nil && *o.UserID == id {
			delete(m.otps, key)
		}
	}
	delete(m.users, strings.ToLower(u.Email))
	delete(m.userByID, id)
	delete(m.userDevices, id)
	return nil
}

func (m *MemoryStorage) DeleteDeviceLocations(deviceID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.locations, deviceID)
	return nil
}

func (m *MemoryStorage) IsDeviceTrusted(userID, fingerprint string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	devs, ok := m.userDevices[userID]
	if !ok {
		return false, nil
	}
	d, ok := devs[fingerprint]
	if !ok {
		return false, nil
	}
	return d.IsTrusted, nil
}

func (m *MemoryStorage) SaveUserDevice(userID, fingerprint, deviceName, platform, osVersion string, isTrusted bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.userDevices[userID] == nil {
		m.userDevices[userID] = make(map[string]*models.UserDevice)
	}
	dev := &models.UserDevice{
		ID:          time.Now().UnixNano(),
		UserID:      userID,
		Fingerprint: fingerprint,
		DeviceName:  deviceName,
		Platform:    platform,
		OsVersion:   osVersion,
		IsTrusted:   isTrusted,
		FirstSeenAt: time.Now(),
		LastSeenAt:  time.Now(),
	}
	m.userDevices[userID][fingerprint] = dev
	return nil
}

func (m *MemoryStorage) CreateOTP(userID *string, phone, otpCode, purpose, preAuthToken string, ttlMinutes int, expected ...int64) (*models.OTPVerification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	h := sha256.Sum256([]byte(otpCode))
	hashStr := hex.EncodeToString(h[:])

	otp := &models.OTPVerification{
		ID:           time.Now().UnixNano(),
		UserID:       userID,
		PhoneNumber:  phone,
		OTPCodeHash:  hashStr,
		Purpose:      purpose,
		PreAuthToken: preAuthToken,
		Attempts:     0,
		MaxAttempts:  3,
		Consumed:     false,
		ExpiresAt:    time.Now().Add(time.Duration(ttlMinutes) * time.Minute),
		CreatedAt:    time.Now(),
	}
	if userID == nil {
		return nil, fmt.Errorf("user required")
	}
	u, exists := m.userByID[*userID]
	if !exists {
		return nil, fmt.Errorf("user not found")
	}
	if len(expected) > 0 && u.AuthVersion != expected[0] {
		return nil, fmt.Errorf("authentication changed; sign in again")
	}
	otp.AuthVersion = u.AuthVersion
	for _, old := range m.otps {
		if old.UserID != nil && userID != nil && *old.UserID == *userID && old.Purpose == purpose {
			old.Consumed = true
		}
	}
	m.otps[preAuthToken] = otp
	copy := *otp
	return &copy, nil
}

func (m *MemoryStorage) GetOTPByPreAuthToken(preAuthToken string) (*models.OTPVerification, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	otp, ok := m.otps[preAuthToken]
	if !ok {
		return nil, fmt.Errorf("invalid or expired verification session")
	}
	copy := *otp
	return &copy, nil
}

func (m *MemoryStorage) VerifyAndConsumeOTP(token, code string) (bool, *models.OTPVerification, error) {
	return m.ConsumeOTP(token, code, "MFA_LOGIN")
}

func (m *MemoryStorage) populateOwnerInfo(dev *models.Device) {
	if dev.OwnerID != nil && *dev.OwnerID != "" {
		if u, ok := m.userByID[*dev.OwnerID]; ok {
			dev.OwnerEmail = u.Email
			dev.OwnerName = u.FullName
			return
		}
	}
	dev.OwnerEmail = ""
	dev.OwnerName = ""
}

func (m *MemoryStorage) GetAllDevices() ([]models.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := []models.Device{}
	for _, dev := range m.devByID {
		dCopy := *dev
		m.populateOwnerInfo(&dCopy)
		result = append(result, dCopy)
	}
	return result, nil
}

func (m *MemoryStorage) GetDevicesByOwner(ownerID string) ([]models.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := []models.Device{}
	for _, dev := range m.devByID {
		if dev.OwnerID != nil && *dev.OwnerID == ownerID {
			dCopy := *dev
			m.populateOwnerInfo(&dCopy)
			result = append(result, dCopy)
		}
	}
	return result, nil
}

func (m *MemoryStorage) GetDeviceByUUID(uuid string) (*models.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devices[uuid]
	if !ok {
		return nil, fmt.Errorf("device not found")
	}
	dCopy := *d
	m.populateOwnerInfo(&dCopy)
	return &dCopy, nil
}

func (m *MemoryStorage) GetDeviceByID(id string) (*models.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devByID[id]
	if !ok {
		return nil, fmt.Errorf("device not found")
	}
	dCopy := *d
	m.populateOwnerInfo(&dCopy)
	return &dCopy, nil
}

func (m *MemoryStorage) GetDeviceByIdentifier(identifier string) (*models.Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	clean := strings.ToUpper(strings.TrimSpace(identifier))
	if clean == "" {
		return nil, fmt.Errorf("empty device identifier")
	}
	for _, dev := range m.devByID {
		if strings.ToUpper(strings.TrimSpace(dev.AssetTag)) == clean ||
			strings.ToUpper(strings.TrimSpace(dev.SerialNumber)) == clean ||
			strings.ToUpper(strings.TrimSpace(dev.DeviceUUID)) == clean {
			dCopy := *dev
			m.populateOwnerInfo(&dCopy)
			return &dCopy, nil
		}
	}
	return nil, fmt.Errorf("device with identifier '%s' not found", identifier)
}

func (m *MemoryStorage) CreateDevice(uuid, serial, name, laptopModel, assetTag, secret, ownerID string) (*models.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.createDeviceLocked(uuid, serial, name, laptopModel, assetTag, secret, ownerID)
}
func (m *MemoryStorage) createDeviceLocked(uuid, serial, name, laptopModel, assetTag, secret, ownerID string) (*models.Device, error) {

	if _, exists := m.devices[uuid]; exists {
		return nil, fmt.Errorf("device with UUID %s already exists", uuid)
	}

	for _, d := range m.devByID {
		if d.SerialNumber == serial {
			return nil, fmt.Errorf("serial already enrolled")
		}
	}
	if ownerID != "" {
		if _, ok := m.userByID[ownerID]; !ok {
			return nil, fmt.Errorf("owner not found")
		}
	}
	id := fmt.Sprintf("dev-%d", time.Now().UnixNano())
	var oID *string
	status := "UNASSIGNED"
	locked := false
	if ownerID != "" {
		oID = &ownerID
		status = "ACTIVE"
	}

	dev := &models.Device{
		ID:           id,
		DeviceUUID:   uuid,
		SerialNumber: serial,
		Name:         name,
		LaptopModel:  laptopModel,
		AssetTag:     assetTag,
		Secret:       secret,
		OwnerID:      oID,
		Locked:       locked,
		Status:       status,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	m.devices[uuid] = dev
	m.devByID[id] = dev
	if ownerID != "" {
		m.ownedSince[id] = time.Now()
	}

	dCopy := *dev
	m.populateOwnerInfo(&dCopy)
	return &dCopy, nil
}

func (m *MemoryStorage) UpdateDevice(id, name, laptopModel, assetTag, status string) (*models.Device, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dev, ok := m.devByID[id]
	if !ok {
		return nil, fmt.Errorf("device not found")
	}

	if name != "" {
		dev.Name = name
	}
	if laptopModel != "" {
		dev.LaptopModel = laptopModel
	}
	if assetTag != "" {
		dev.AssetTag = assetTag
	}
	if status != "" {
		dev.Status = status
	}
	dev.UpdatedAt = time.Now()

	dCopy := *dev
	m.populateOwnerInfo(&dCopy)
	return &dCopy, nil
}

func (m *MemoryStorage) DeleteDevice(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	dev, ok := m.devByID[id]
	if !ok {
		return fmt.Errorf("device not found")
	}

	delete(m.devices, dev.DeviceUUID)
	delete(m.devByID, id)
	delete(m.locations, id)
	delete(m.pairing, id)
	delete(m.ownedSince, id)
	delete(m.heartbeats, id)
	for key, t := range m.transfers {
		if t.DeviceID == id {
			delete(m.transfers, key)
		}
	}
	return nil
}

func (m *MemoryStorage) BindDevice(id, userID string) error { return m.assign(id, userID, false) }

func (m *MemoryStorage) UnbindDevice(id string) error {
	return m.UpdateDeviceOwner(id, nil, "UNASSIGNED")
}

func (m *MemoryStorage) UpdateDeviceLock(id string, locked bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	dev, ok := m.devByID[id]
	if !ok {
		return fmt.Errorf("device not found")
	}
	dev.Locked = locked
	dev.UpdatedAt = time.Now()
	return nil
}

func (m *MemoryStorage) SaveLocation(loc *models.Location) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	list := m.locations[loc.DeviceID]
	index := sort.Search(len(list), func(i int) bool { return !list[i].Timestamp.Before(loc.Timestamp) })
	if index < len(list) && list[index].Timestamp.Equal(loc.Timestamp) {
		return nil
	}
	m.nextLocationID++
	loc.ID = m.nextLocationID
	loc.CreatedAt = time.Now()
	list = append(list, models.Location{})
	copy(list[index+1:], list[index:])
	list[index] = *loc
	if len(list) > 10000 {
		list = list[1:]
	}
	m.locations[loc.DeviceID] = list
	return nil
}

func (m *MemoryStorage) GetLatestLocation(deviceID string) (*models.Location, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	locs, ok := m.locations[deviceID]
	if !ok || len(locs) == 0 {
		return nil, fmt.Errorf("no location fix for device")
	}
	latest := locs[0]
	for _, loc := range locs[1:] {
		if loc.Timestamp.After(latest.Timestamp) {
			latest = loc
		}
	}
	return &latest, nil
}

func (m *MemoryStorage) GetLocationHistory(deviceID string, from, to time.Time) ([]models.Location, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	locs, ok := m.locations[deviceID]
	if !ok {
		return []models.Location{}, nil
	}

	res := []models.Location{}
	for _, l := range locs {
		if (l.Timestamp.After(from) || l.Timestamp.Equal(from)) && (l.Timestamp.Before(to) || l.Timestamp.Equal(to)) {
			res = append(res, l)
		}
	}
	return res, nil
}

func (m *MemoryStorage) CreateTransfer(deviceID, oldOwnerID, token string, durationMinutes int) (*models.DeviceTransfer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dev, ok := m.devByID[deviceID]
	if !ok {
		return nil, fmt.Errorf("device not found")
	}

	if dev.OwnerID == nil || *dev.OwnerID != oldOwnerID {
		return nil, fmt.Errorf("ownership changed")
	}
	for _, old := range m.transfers {
		if old.DeviceID == deviceID && old.Status == "PENDING" {
			old.Status = "CANCELLED"
		}
	}
	tr := &models.DeviceTransfer{
		ID:         fmt.Sprintf("tr-%d", time.Now().UnixNano()),
		DeviceID:   dev.ID,
		DeviceUUID: dev.DeviceUUID,
		OldOwnerID: &oldOwnerID,
		Token:      token,
		ExpiresAt:  time.Now().Add(time.Duration(durationMinutes) * time.Minute),
		Status:     "PENDING",
		CreatedAt:  time.Now(),
	}
	tr.Token = hashToken(token)
	m.transfers[tr.Token] = tr
	copy := *tr
	copy.Token = token
	return &copy, nil
}

func (m *MemoryStorage) GetTransferByToken(token string) (*models.DeviceTransfer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tr, ok := m.transfers[hashToken(token)]
	if !ok {
		return nil, fmt.Errorf("invalid or non-existent token")
	}
	if time.Now().After(tr.ExpiresAt) {
		// expiry is validated without mutating under a read lock
		return nil, fmt.Errorf("transfer token expired")
	}
	if tr.Status != "PENDING" {
		return nil, fmt.Errorf("token already used or invalid")
	}
	copy := *tr
	return &copy, nil
}

func (m *MemoryStorage) CompleteTransfer(transferID, newOwnerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var tr *models.DeviceTransfer
	for _, t := range m.transfers {
		if t.ID == transferID {
			tr = t
			break
		}
	}
	if tr == nil {
		return fmt.Errorf("transfer record not found")
	}

	dev, ok := m.devByID[tr.DeviceID]
	if !ok {
		return fmt.Errorf("device not found")
	}

	if tr.Status != "PENDING" || time.Now().After(tr.ExpiresAt) || dev.OwnerID == nil || tr.OldOwnerID == nil || *dev.OwnerID != *tr.OldOwnerID {
		return fmt.Errorf("transfer is no longer valid")
	}
	if _, ok := m.userByID[newOwnerID]; !ok {
		return fmt.Errorf("user not found")
	}
	for _, other := range m.transfers {
		if other.DeviceID == dev.ID && other.Status == "PENDING" {
			other.Status = "CANCELLED"
		}
	}
	m.ownedSince[dev.ID] = time.Now()
	delete(m.pairing, dev.ID)
	tr.NewOwnerID = &newOwnerID
	tr.Status = "COMPLETED"

	dev.OwnerID = &newOwnerID
	dev.Status = "ACTIVE"
	dev.Locked = false
	dev.UpdatedAt = time.Now()
	return nil
}

// ----------------------------------------------------
// PostgresStorage Implementations
// ----------------------------------------------------

func scanUserRow(scanner interface {
	Scan(dest ...interface{}) error
}) (*models.User, error) {
	u := &models.User{}
	var phone sql.NullString
	var phoneVerified sql.NullBool
	var googleID sql.NullString
	var pinHash sql.NullString
	var sessionID sql.NullString
	var fingerprint sql.NullString
	var lastLogin sql.NullTime
	var pinSet sql.NullTime

	err := scanner.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Role,
		&phone, &phoneVerified, &googleID, &pinHash, &sessionID, &fingerprint,
		&lastLogin, &pinSet, &u.CreatedAt, &u.UpdatedAt, &u.AuthVersion, &u.IsActive, &u.Disabled,
	)
	if err != nil {
		return nil, err
	}
	if phone.Valid {
		u.PhoneNumber = phone.String
	}
	if phoneVerified.Valid {
		u.PhoneVerified = phoneVerified.Bool
	}
	if googleID.Valid {
		u.GoogleID = googleID.String
	}
	if pinHash.Valid && pinHash.String != "" {
		u.PinHash = pinHash.String
		u.HasPin = true
	}
	if sessionID.Valid {
		u.ActiveSessionID = sessionID.String
	}
	if fingerprint.Valid {
		u.ActiveDeviceFingerprint = fingerprint.String
	}
	if lastLogin.Valid {
		u.LastLoginAt = &lastLogin.Time
	}
	if pinSet.Valid {
		u.PinSetAt = &pinSet.Time
	}
	copy := *u
	return &copy, nil
}

const userSelectFields = `
	id, email, password_hash, full_name, role, phone_number, phone_verified,
	google_id, pin_hash, active_session_id, active_device_fingerprint,
	last_login_at, pin_set_at, created_at, updated_at, auth_version, is_active, disabled
`

func (p *PostgresStorage) CreateUser(email, passwordHash, fullName, role string) (*models.User, error) {
	return p.CreateUserWithPhone(email, passwordHash, fullName, role, "")
}

func (p *PostgresStorage) CreateUserWithPhone(email, passwordHash, fullName, role, phone string) (*models.User, error) {
	query := `INSERT INTO users (email, password_hash, full_name, role, phone_number, is_active)
	          VALUES ($1, $2, $3, $4, NULLIF($5, ''), false)
	          RETURNING ` + userSelectFields
	return scanUserRow(p.db.QueryRow(query, email, passwordHash, fullName, role, phone))
}

func (p *PostgresStorage) GetUserByEmail(email string) (*models.User, error) {
	query := `SELECT ` + userSelectFields + ` FROM users WHERE LOWER(email) = LOWER($1)`
	return scanUserRow(p.db.QueryRow(query, email))
}

func (p *PostgresStorage) GetUserByID(id string) (*models.User, error) {
	query := `SELECT ` + userSelectFields + ` FROM users WHERE id = $1`
	return scanUserRow(p.db.QueryRow(query, id))
}

func (p *PostgresStorage) GetUserByPhone(phone string) (*models.User, error) {
	rows, e := p.db.Query(`SELECT `+userSelectFields+` FROM users WHERE phone_number=$1 AND phone_verified AND is_active AND NOT disabled LIMIT 2`, phone)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var found *models.User
	for rows.Next() {
		if found != nil {
			return nil, fmt.Errorf("ambiguous recovery phone; use email")
		}
		found, e = scanUserRow(rows)
		if e != nil {
			return nil, e
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if found == nil {
		return nil, fmt.Errorf("no verified recovery account")
	}
	return found, nil
}

func (p *PostgresStorage) GetUserByGoogleID(googleID string) (*models.User, error) {
	query := `SELECT ` + userSelectFields + ` FROM users WHERE google_id = $1`
	return scanUserRow(p.db.QueryRow(query, googleID))
}

func (p *PostgresStorage) CreateGoogleUser(email, fullName, googleID string) (*models.User, error) {
	query := `
		INSERT INTO users (email, password_hash, full_name, role, google_id, is_active)
		VALUES ($1, '', $2, 'user', $3, false)
				RETURNING ` + userSelectFields
	return scanUserRow(p.db.QueryRow(query, email, fullName, googleID))
}

func (p *PostgresStorage) ActivateUser(id string) error {
	return checked(p.db.Exec(`UPDATE users SET is_active = true, auth_version = auth_version + 1, updated_at = NOW() WHERE id = $1 AND NOT disabled`, id))
}

func (p *PostgresStorage) SetUserActive(id string, active bool) error {
	return checked(p.db.Exec(`UPDATE users SET is_active = $1, disabled = NOT $1, auth_version = auth_version + 1, updated_at = NOW() WHERE id = $2`, active, id))
}

func (p *PostgresStorage) UpdateUserSession(userID, sessionID, fingerprint string) error {
	query := `UPDATE users SET active_session_id = $1, active_device_fingerprint = $2, last_login_at = NOW(), updated_at = NOW() WHERE id = $3`
	_, err := p.db.Exec(query, sessionID, fingerprint, userID)
	return err
}

func (p *PostgresStorage) UpdateUserPassword(userID, newPasswordHash string) error {
	query := `UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`
	_, err := p.db.Exec(query, newPasswordHash, userID)
	return err
}

func (p *PostgresStorage) SetUserPIN(userID, pinHash string) error {
	query := `UPDATE users SET pin_hash = $1, pin_set_at = NOW(), updated_at = NOW() WHERE id = $2`
	_, err := p.db.Exec(query, pinHash, userID)
	return err
}

func (p *PostgresStorage) ListUsers() ([]models.User, error) {
	query := `SELECT ` + userSelectFields + ` FROM users ORDER BY full_name ASC`
	rows, err := p.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		u, err := scanUserRow(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, *u)
	}
	return users, rows.Err()
}

func (p *PostgresStorage) UpdateUser(id, fullName, email, phone, role string, active ...bool) (*models.User, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var oldPhone sql.NullString
	var oldRole, oldEmail string
	if e = tx.QueryRow(`SELECT phone_number,role,email FROM users WHERE id=$1::uuid FOR UPDATE`, id).Scan(&oldPhone, &oldRole, &oldEmail); e != nil {
		return nil, e
	}
	if oldPhone.String != phone || oldRole != role || oldEmail != strings.ToLower(strings.TrimSpace(email)) {
		if _, e = tx.Exec(`UPDATE otp_verifications SET consumed=true WHERE user_id=$1::uuid`, id); e != nil {
			return nil, e
		}
	}
	if len(active) > 0 {
		if _, e = tx.Exec(`UPDATE users SET is_active=$2,disabled=NOT $2,auth_version=auth_version+1 WHERE id=$1`, id, active[0]); e != nil {
			return nil, e
		}
	}
	query := `UPDATE users SET full_name=$1::text,email=LOWER(TRIM($2::text)),phone_verified=CASE WHEN COALESCE(phone_number,'')=$3::text THEN phone_verified ELSE false END,phone_number=NULLIF($3::text,''),role=$4::text,auth_version=auth_version+CASE WHEN COALESCE(phone_number,'')<>$3::text OR role<>$4::text OR email<>LOWER(TRIM($2::text)) THEN 1 ELSE 0 END,updated_at=NOW() WHERE id=$5 RETURNING ` + userSelectFields
	u, e := scanUserRow(tx.QueryRow(query, fullName, email, phone, role, id))
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return u, nil
}

func (p *PostgresStorage) DeleteUser(id string) error {
	tx, err := p.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id FROM devices WHERE owner_id=$1 FOR UPDATE`, id)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var device string
		if err = rows.Scan(&device); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, device)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, device := range ids {
		if err = changeOwner(tx, device, nil, "UNASSIGNED"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM otp_verifications WHERE user_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM user_devices WHERE user_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ownership_intervals WHERE user_id = $1`, id); err != nil {
		return err
	}
	if err := checked(tx.Exec(`DELETE FROM users WHERE id = $1`, id)); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *PostgresStorage) DeleteDeviceLocations(deviceID string) error {
	_, err := p.db.Exec(`DELETE FROM device_locations WHERE device_id = $1`, deviceID)
	return err
}

func (p *PostgresStorage) GetAllDevices() ([]models.Device, error) {
	query := `
		SELECT d.id, d.device_uuid, d.serial_number, d.name, COALESCE(d.laptop_model, ''), COALESCE(d.asset_tag, ''), d.secret,
		       d.owner_id, COALESCE(u.email, ''), COALESCE(u.full_name, ''), d.locked, d.status, d.created_at, d.updated_at
		FROM devices d
		LEFT JOIN users u ON d.owner_id = u.id
		ORDER BY d.created_at DESC`
	rows, err := p.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []models.Device{}
	for rows.Next() {
		var d models.Device
		if err := rows.Scan(&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.OwnerEmail, &d.OwnerName, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		} else {
			list = append(list, d)
		}
	}
	return list, rows.Err()
}

func (p *PostgresStorage) GetDevicesByOwner(ownerID string) ([]models.Device, error) {
	query := `
		SELECT d.id, d.device_uuid, d.serial_number, d.name, COALESCE(d.laptop_model, ''), COALESCE(d.asset_tag, ''), d.secret,
		       d.owner_id, COALESCE(u.email, ''), COALESCE(u.full_name, ''), d.locked, d.status, d.created_at, d.updated_at
		FROM devices d
		LEFT JOIN users u ON d.owner_id = u.id
		WHERE d.owner_id = $1`
	rows, err := p.db.Query(query, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []models.Device{}
	for rows.Next() {
		var d models.Device
		if err := rows.Scan(&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.OwnerEmail, &d.OwnerName, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		} else {
			list = append(list, d)
		}
	}
	return list, rows.Err()
}

func (p *PostgresStorage) GetDeviceByUUID(uuid string) (*models.Device, error) {
	d := &models.Device{}
	query := `
		SELECT d.id, d.device_uuid, d.serial_number, d.name, COALESCE(d.laptop_model, ''), COALESCE(d.asset_tag, ''), d.secret,
		       d.owner_id, COALESCE(u.email, ''), COALESCE(u.full_name, ''), d.locked, d.status, d.created_at, d.updated_at
		FROM devices d
		LEFT JOIN users u ON d.owner_id = u.id
		WHERE d.device_uuid = $1`
	err := p.db.QueryRow(query, uuid).Scan(&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.OwnerEmail, &d.OwnerName, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (p *PostgresStorage) GetDeviceByID(id string) (*models.Device, error) {
	return getDeviceSQL(p.db, id)
}
func getDeviceSQL(db deviceInserter, id string) (*models.Device, error) {
	d := &models.Device{}
	query := `
		SELECT d.id, d.device_uuid, d.serial_number, d.name, COALESCE(d.laptop_model, ''), COALESCE(d.asset_tag, ''), d.secret,
		       d.owner_id, COALESCE(u.email, ''), COALESCE(u.full_name, ''), d.locked, d.status, d.created_at, d.updated_at
		FROM devices d
		LEFT JOIN users u ON d.owner_id = u.id
		WHERE d.id = $1`
	err := db.QueryRow(query, id).Scan(&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.OwnerEmail, &d.OwnerName, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (p *PostgresStorage) GetDeviceByIdentifier(identifier string) (*models.Device, error) {
	d := &models.Device{}
	clean := strings.TrimSpace(identifier)
	if clean == "" {
		return nil, fmt.Errorf("empty device identifier")
	}
	query := `
		SELECT d.id, d.device_uuid, d.serial_number, d.name, COALESCE(d.laptop_model, ''), COALESCE(d.asset_tag, ''), d.secret,
		       d.owner_id, COALESCE(u.email, ''), COALESCE(u.full_name, ''), d.locked, d.status, d.created_at, d.updated_at
		FROM devices d
		LEFT JOIN users u ON d.owner_id = u.id
		WHERE UPPER(TRIM(d.asset_tag)) = UPPER(TRIM($1))
		   OR UPPER(TRIM(d.serial_number)) = UPPER(TRIM($1))
		   OR UPPER(TRIM(d.device_uuid)) = UPPER(TRIM($1))
		LIMIT 1`
	err := p.db.QueryRow(query, clean).Scan(&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.OwnerEmail, &d.OwnerName, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (p *PostgresStorage) CreateDevice(uuid, serial, name, laptopModel, assetTag, secret, ownerID string) (*models.Device, error) {
	return createDeviceSQL(p.db, uuid, serial, name, laptopModel, assetTag, secret, ownerID)
}

type deviceInserter interface {
	QueryRow(string, ...interface{}) *sql.Row
}

func createDeviceSQL(db deviceInserter, uuid, serial, name, laptopModel, assetTag, secret, ownerID string) (*models.Device, error) {
	d := &models.Device{}
	query := `INSERT INTO devices (device_uuid, serial_number, name, laptop_model, asset_tag, secret, owner_id, locked, status,owned_since)
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9,CASE WHEN $7::uuid IS NULL THEN NULL ELSE NOW() END)
	          RETURNING id, device_uuid, serial_number, name, laptop_model, asset_tag, secret, owner_id, locked, status, created_at, updated_at`
	var oID *string
	status := "UNASSIGNED"
	locked := false
	if ownerID != "" {
		oID = &ownerID
		status = "ACTIVE"
	}
	err := db.QueryRow(query, uuid, serial, name, laptopModel, assetTag, secret, oID, locked, status).Scan(
		&d.ID, &d.DeviceUUID, &d.SerialNumber, &d.Name, &d.LaptopModel, &d.AssetTag, &d.Secret, &d.OwnerID, &d.Locked, &d.Status, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (p *PostgresStorage) UpdateDevice(id, name, laptopModel, assetTag, status string) (*models.Device, error) {
	query := `
		UPDATE devices
		SET name = COALESCE(NULLIF($1, ''), name),
		    laptop_model = COALESCE(NULLIF($2, ''), laptop_model),
		    asset_tag = COALESCE(NULLIF($3, ''), asset_tag),
		    status = COALESCE(NULLIF($4, ''), status),
		    updated_at = NOW()
		WHERE id = $5`
	_, err := p.db.Exec(query, name, laptopModel, assetTag, status, id)
	if err != nil {
		return nil, err
	}
	return p.GetDeviceByID(id)
}

func (p *PostgresStorage) DeleteDevice(id string) error {
	_, err := p.db.Exec(`DELETE FROM devices WHERE id = $1`, id)
	return err
}

func (p *PostgresStorage) BindDevice(id, userID string) error { return p.assign(id, userID, false) }

func (p *PostgresStorage) UnbindDevice(id string) error {
	return p.UpdateDeviceOwner(id, nil, "UNASSIGNED")
}

func (p *PostgresStorage) UpdateDeviceLock(id string, locked bool) error {
	_, err := p.db.Exec(`UPDATE devices SET locked = $1, updated_at = NOW() WHERE id = $2`, locked, id)
	return err
}

func (p *PostgresStorage) SaveLocation(loc *models.Location) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id string
	if e = tx.QueryRow(`SELECT id FROM devices WHERE id=$1 FOR UPDATE`, loc.DeviceID).Scan(&id); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM device_locations WHERE device_id=$1 AND timestamp=$2)`, loc.DeviceID, loc.Timestamp).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	e = tx.QueryRow(`INSERT INTO device_locations(device_id,device_uuid,latitude,longitude,speed,heading,battery,signal,timestamp)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)RETURNING id,created_at`, loc.DeviceID, loc.DeviceUUID, loc.Latitude, loc.Longitude, loc.Speed, loc.Heading, loc.Battery, loc.Signal, loc.Timestamp).Scan(&loc.ID, &loc.CreatedAt)
	if e != nil {
		return e
	}
	return tx.Commit()
}

func (p *PostgresStorage) GetLatestLocation(deviceID string) (*models.Location, error) {
	loc := &models.Location{}
	query := `
		SELECT id, device_id, device_uuid, latitude, longitude, speed, heading, battery, signal, timestamp, created_at
		FROM device_locations
		WHERE device_id = $1
		ORDER BY timestamp DESC
		LIMIT 1`
	err := p.db.QueryRow(query, deviceID).Scan(
		&loc.ID, &loc.DeviceID, &loc.DeviceUUID, &loc.Latitude, &loc.Longitude,
		&loc.Speed, &loc.Heading, &loc.Battery, &loc.Signal, &loc.Timestamp, &loc.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return loc, nil
}

func (p *PostgresStorage) GetLocationHistory(deviceID string, from, to time.Time) ([]models.Location, error) {
	query := `
		SELECT id, device_id, device_uuid, latitude, longitude, speed, heading, battery, signal, timestamp, created_at
		FROM device_locations
		WHERE device_id = $1 AND timestamp >= $2 AND timestamp <= $3
		ORDER BY timestamp ASC LIMIT 5001`
	rows, err := p.db.Query(query, deviceID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []models.Location{}
	for rows.Next() {
		var loc models.Location
		if err := rows.Scan(&loc.ID, &loc.DeviceID, &loc.DeviceUUID, &loc.Latitude, &loc.Longitude, &loc.Speed, &loc.Heading, &loc.Battery, &loc.Signal, &loc.Timestamp, &loc.CreatedAt); err != nil {
			return nil, err
		} else {
			list = append(list, loc)
		}
	}
	return list, rows.Err()
}

func (p *PostgresStorage) CreateTransfer(deviceID, oldOwnerID, token string, minutes int) (*models.DeviceTransfer, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var owner sql.NullString
	if e = tx.QueryRow(`SELECT owner_id FROM devices WHERE id=$1 FOR UPDATE`, deviceID).Scan(&owner); e != nil {
		return nil, e
	}
	if !owner.Valid || owner.String != oldOwnerID {
		return nil, fmt.Errorf("ownership changed")
	}
	if _, e = tx.Exec(`UPDATE device_transfers SET status='CANCELLED' WHERE device_id=$1 AND status='PENDING'`, deviceID); e != nil {
		return nil, e
	}
	t := &models.DeviceTransfer{}
	e = tx.QueryRow(`INSERT INTO device_transfers(device_id,old_owner_id,token,expires_at,status)VALUES($1,$2,$3,NOW()+INTERVAL '1 minute'*$4,'PENDING')RETURNING id,device_id,old_owner_id,expires_at,status,created_at`, deviceID, oldOwnerID, hashToken(token), minutes).Scan(&t.ID, &t.DeviceID, &t.OldOwnerID, &t.ExpiresAt, &t.Status, &t.CreatedAt)
	if e != nil {
		return nil, e
	}
	t.Token = token
	return t, tx.Commit()
}

func (p *PostgresStorage) GetTransferByToken(token string) (*models.DeviceTransfer, error) {
	tr := &models.DeviceTransfer{}
	query := `
		SELECT id, device_id, old_owner_id, new_owner_id, token, expires_at, status, created_at
		FROM device_transfers
		WHERE token = $1 AND status = 'PENDING' AND expires_at > NOW()`
	err := p.db.QueryRow(query, hashToken(token)).Scan(
		&tr.ID, &tr.DeviceID, &tr.OldOwnerID, &tr.NewOwnerID, &tr.Token, &tr.ExpiresAt, &tr.Status, &tr.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	copy := *tr
	return &copy, nil
}

func (p *PostgresStorage) CompleteTransfer(transferID, newOwnerID string) error {
	tx, e := p.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var deviceID string
	if e = tx.QueryRow(`SELECT device_id FROM device_transfers WHERE id=$1`, transferID).Scan(&deviceID); e != nil {
		return e
	}
	var owner sql.NullString
	if e = tx.QueryRow(`SELECT owner_id FROM devices WHERE id=$1 FOR UPDATE`, deviceID).Scan(&owner); e != nil {
		return e
	}
	var oldOwner sql.NullString
	var expires time.Time
	var status string
	if e = tx.QueryRow(`SELECT old_owner_id,expires_at,status FROM device_transfers WHERE id=$1 FOR UPDATE`, transferID).Scan(&oldOwner, &expires, &status); e != nil {
		return e
	}
	if status != "PENDING" || time.Now().After(expires) || !owner.Valid || !oldOwner.Valid || owner.String != oldOwner.String {
		return fmt.Errorf("transfer is no longer valid")
	}
	if e = changeOwner(tx, deviceID, &newOwnerID, "ACTIVE"); e != nil {
		return e
	}
	if _, e = tx.Exec(`UPDATE device_transfers SET new_owner_id=$1,status='COMPLETED' WHERE id=$2`, newOwnerID, transferID); e != nil {
		return e
	}
	return tx.Commit()
}

func (p *PostgresStorage) IsDeviceTrusted(userID, fingerprint string) (bool, error) {
	var isTrusted bool
	query := `SELECT is_trusted FROM user_devices WHERE user_id = $1 AND fingerprint = $2`
	err := p.db.QueryRow(query, userID, fingerprint).Scan(&isTrusted)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return isTrusted, nil
}

func (p *PostgresStorage) SaveUserDevice(userID, fingerprint, deviceName, platform, osVersion string, isTrusted bool) error {
	query := `
		INSERT INTO user_devices (user_id, fingerprint, device_name, platform, os_version, is_trusted, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (user_id, fingerprint) DO UPDATE
		SET device_name = EXCLUDED.device_name,
		    platform = EXCLUDED.platform,
		    os_version = EXCLUDED.os_version,
		    is_trusted = EXCLUDED.is_trusted,
		    last_seen_at = NOW()`
	_, err := p.db.Exec(query, userID, fingerprint, deviceName, platform, osVersion, isTrusted)
	return err
}

func (p *PostgresStorage) CreateOTP(userID *string, phone, otpCode, purpose, preAuthToken string, ttlMinutes int, expected ...int64) (*models.OTPVerification, error) {
	tx, e := p.db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if userID == nil {
		return nil, fmt.Errorf("user required")
	}
	var id string
	var version int64
	if e = tx.QueryRow(`SELECT id,auth_version FROM users WHERE id=$1 FOR UPDATE`, *userID).Scan(&id, &version); e != nil {
		return nil, e
	}
	if len(expected) > 0 && version != expected[0] {
		return nil, fmt.Errorf("authentication changed; sign in again")
	}
	if _, e = tx.Exec(`UPDATE otp_verifications SET consumed=true WHERE user_id=$1 AND purpose=$2 AND NOT consumed`, *userID, purpose); e != nil {
		return nil, e
	}
	otp := &models.OTPVerification{}
	h := sha256.Sum256([]byte(otpCode))
	hashStr := hex.EncodeToString(h[:])

	query := `
		INSERT INTO otp_verifications (user_id, phone_number, otp_code_hash, purpose, pre_auth_token, expires_at,auth_version)
		VALUES ($1, $2, $3, $4, $5, NOW() + INTERVAL '1 minute' * $6,$7)
		RETURNING id, user_id, phone_number, purpose, pre_auth_token, attempts, max_attempts, consumed, expires_at, created_at`
	err := tx.QueryRow(query, userID, phone, hashStr, purpose, preAuthToken, ttlMinutes, version).Scan(
		&otp.ID, &otp.UserID, &otp.PhoneNumber, &otp.Purpose, &otp.PreAuthToken,
		&otp.Attempts, &otp.MaxAttempts, &otp.Consumed, &otp.ExpiresAt, &otp.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	otp.OTPCodeHash = hashStr
	otp.AuthVersion = version
	copy := *otp
	return &copy, tx.Commit()
}

func (p *PostgresStorage) GetOTPByPreAuthToken(preAuthToken string) (*models.OTPVerification, error) {
	otp := &models.OTPVerification{}
	query := `
		SELECT id, user_id, phone_number, otp_code_hash, purpose, pre_auth_token, attempts, max_attempts, consumed, expires_at, created_at,auth_version
		FROM otp_verifications
		WHERE pre_auth_token = $1`
	err := p.db.QueryRow(query, preAuthToken).Scan(
		&otp.ID, &otp.UserID, &otp.PhoneNumber, &otp.OTPCodeHash, &otp.Purpose,
		&otp.PreAuthToken, &otp.Attempts, &otp.MaxAttempts, &otp.Consumed, &otp.ExpiresAt, &otp.CreatedAt, &otp.AuthVersion,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("invalid or expired verification session")
		}
		return nil, err
	}
	copy := *otp
	return &copy, nil
}

func (p *PostgresStorage) VerifyAndConsumeOTP(token, code string) (bool, *models.OTPVerification, error) {
	return p.ConsumeOTP(token, code, "MFA_LOGIN")
}
