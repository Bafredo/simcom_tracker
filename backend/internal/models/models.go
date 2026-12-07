package models

import (
	"encoding/json"
	"time"
)

// User represents an organization or individual user (Admin / Employee)
type User struct {
	AuthVersion             int64      `json:"-"`
	ID                      string     `json:"id"`
	Email                   string     `json:"email"`
	PasswordHash            string     `json:"-"`
	FullName                string     `json:"fullName"`
	Role                    string     `json:"role"` // admin, user
	Disabled                bool       `json:"disabled"`
	IsActive                bool       `json:"isActive"`
	PhoneNumber             string     `json:"phoneNumber,omitempty"`
	PhoneVerified           bool       `json:"phoneVerified"`
	GoogleID                string     `json:"-"`
	PinHash                 string     `json:"-"`
	HasPin                  bool       `json:"hasPin"`
	ActiveSessionID         string     `json:"-"`
	ActiveDeviceFingerprint string     `json:"-"`
	LastLoginAt             *time.Time `json:"lastLoginAt,omitempty"`
	PinSetAt                *time.Time `json:"pinSetAt,omitempty"`
	CreatedAt               time.Time  `json:"createdAt"`
	UpdatedAt               time.Time  `json:"updatedAt"`
}

// UserDevice represents an enrolled/trusted mobile or web device bound to a user
type UserDevice struct {
	ID          int64     `json:"id"`
	UserID      string    `json:"userId"`
	Fingerprint string    `json:"fingerprint"`
	DeviceName  string    `json:"deviceName"`
	Platform    string    `json:"platform"`
	OsVersion   string    `json:"osVersion"`
	IsTrusted   bool      `json:"isTrusted"`
	FirstSeenAt time.Time `json:"firstSeenAt"`
	LastSeenAt  time.Time `json:"lastSeenAt"`
}

// OTPVerification represents a transient OTP code for SMS MFA or Password Reset
type OTPVerification struct {
	AuthVersion  int64     `json:"-"`
	ID           int64     `json:"id"`
	UserID       *string   `json:"userId,omitempty"`
	PhoneNumber  string    `json:"phoneNumber"`
	OTPCodeHash  string    `json:"-"`
	Purpose      string    `json:"purpose"` // MFA_LOGIN, PASSWORD_RESET, PHONE_VERIFY
	PreAuthToken string    `json:"preAuthToken"`
	Attempts     int       `json:"attempts"`
	MaxAttempts  int       `json:"maxAttempts"`
	Consumed     bool      `json:"consumed"`
	ExpiresAt    time.Time `json:"expiresAt"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Device represents a laptop tracker (ESP32-S3 + SIM7670G)
type Device struct {
	ID           string     `json:"id"`
	DeviceUUID   string     `json:"deviceUuid"` // e.g. TRK-1001 / FRD-1001
	SerialNumber string     `json:"serialNumber"`
	Name         string     `json:"name"`        // e.g. "Fred's ThinkPad X390"
	LaptopModel  string     `json:"laptopModel"` // e.g. "Lenovo ThinkPad X390"
	AssetTag     string     `json:"assetTag"`    // e.g. "ASSET-0941"
	Secret       string     `json:"-"`
	OwnedSince   *time.Time `json:"ownedSince,omitempty"`
	OwnerID      *string    `json:"ownerId,omitempty"`
	OwnerEmail   string     `json:"ownerEmail,omitempty"`
	OwnerName    string     `json:"ownerName,omitempty"`
	Locked       bool       `json:"locked"`
	Status       string     `json:"status"` // ACTIVE, UNASSIGNED, MAINTENANCE, LOST_STOLEN
	CreatedAt    time.Time  `json:"createdAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

// Location represents a GPS telemetry fix for the laptop
type Location struct {
	ID         int64     `json:"id"`
	DeviceID   string    `json:"deviceId"`
	DeviceUUID string    `json:"deviceUuid"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	Speed      float64   `json:"speed"`
	Heading    float64   `json:"heading"`
	Battery    int       `json:"battery"` // % 0-100
	Signal     int       `json:"signal"`  // RSSI dBm
	Timestamp  time.Time `json:"timestamp"`
	CreatedAt  time.Time `json:"createdAt"`
}

// DeviceTransfer handles token-based device transfers between users
type DeviceTransfer struct {
	ID         string    `json:"id"`
	DeviceID   string    `json:"deviceId"`
	DeviceUUID string    `json:"deviceUuid"`
	OldOwnerID *string   `json:"oldOwnerId,omitempty"`
	NewOwnerID *string   `json:"newOwnerId,omitempty"`
	Token      string    `json:"token"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Status     string    `json:"status"` // PENDING, COMPLETED, EXPIRED
	CreatedAt  time.Time `json:"createdAt"`
}

// TelemetryPayload parsed from MQTT topic trackers/{deviceUuid}/telemetry
type TelemetryPayload struct {
	HasFix    *bool   `json:"has_fix,omitempty"`
	DeviceID  string  `json:"deviceId"` // DeviceUUID
	Secret    string  `json:"secret,omitempty"`
	Timestamp int64   `json:"timestamp"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Speed     float64 `json:"speed"`
	Heading   float64 `json:"heading"`
	Battery   int     `json:"battery"`
	Signal    int     `json:"signal"`
}

func (t *TelemetryPayload) UnmarshalJSON(data []byte) error {
	type Alias TelemetryPayload
	var a Alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*t = TelemetryPayload(a)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	aliases := map[string][]string{"deviceId": {"device_uuid", "deviceUuid"}, "latitude": {"lat"}, "longitude": {"lng", "lon"}, "signal": {"csq"}}
	for key, keys := range aliases {
		if _, ok := fields[key]; ok {
			continue
		}
		for _, alt := range keys {
			if v, ok := fields[alt]; ok {
				switch key {
				case "deviceId":
					if err := json.Unmarshal(v, &t.DeviceID); err != nil {
						return err
					}
				case "latitude":
					if err := json.Unmarshal(v, &t.Latitude); err != nil {
						return err
					}
				case "longitude":
					if err := json.Unmarshal(v, &t.Longitude); err != nil {
						return err
					}
				case "signal":
					var csq int
					if err := json.Unmarshal(v, &csq); err != nil {
						return err
					}
					if csq >= 0 && csq <= 31 {
						t.Signal = -113 + 2*csq
					} else {
						t.Signal = -113
					}
				}
				break
			}
		}
	}
	if _, ok := fields["battery"]; !ok {
		t.Battery = 100
	}
	if _, ok := fields["latitude"]; !ok {
		if _, ok = fields["lat"]; !ok {
			v := false
			t.HasFix = &v
		}
	}
	_, lng := fields["longitude"]
	_, lon := fields["lon"]
	_, shortLng := fields["lng"]
	if !lng && !lon && !shortLng {
		v := false
		t.HasFix = &v
	}
	return nil
}

// CommandPayload sent to trackers/{deviceUuid}/commands
type CommandPayload struct {
	CommandID string                 `json:"commandId"`
	ExpiresAt int64                  `json:"expiresAt"`
	Command   string                 `json:"command"` // FACTORY_RESET, LOCATE
	Params    map[string]interface{} `json:"params,omitempty"`
	IssuedAt  int64                  `json:"issuedAt"`
	Signature string                 `json:"signature,omitempty"`
}

// WSMessage outgoing to WebSockets
type WSMessage struct {
	Type      string      `json:"type"` // TELEMETRY_UPDATE, BINDING_UPDATE, SESSION_TERMINATED
	DeviceID  string      `json:"deviceId,omitempty"`
	Timestamp int64       `json:"timestamp"`
	Data      interface{} `json:"data"`
}

// Auth Requests/Responses
type RegisterReq struct {
	Platform    string `json:"platform,omitempty"`
	Email       string `json:"email"`
	Password    string `json:"password"`
	FullName    string `json:"fullName"`
	PhoneNumber string `json:"phoneNumber,omitempty"`
	Role        string `json:"role,omitempty"`
}

type LoginReq struct {
	Email             string `json:"email"`
	Password          string `json:"password"`
	DeviceFingerprint string `json:"deviceFingerprint"`
	DeviceName        string `json:"deviceName,omitempty"`
	Platform          string `json:"platform,omitempty"`
	OsVersion         string `json:"osVersion,omitempty"`
	AppSignature      string `json:"appSignature,omitempty"` // For SMS AutoRead hash
}

type MFAVerifyReq struct {
	PreAuthToken      string `json:"preAuthToken"`
	OTPCode           string `json:"otpCode"`
	DeviceFingerprint string `json:"deviceFingerprint"`
	DeviceName        string `json:"deviceName,omitempty"`
	Platform          string `json:"platform,omitempty"`
	OsVersion         string `json:"osVersion,omitempty"`
	TrustDevice       bool   `json:"trustDevice"`
}

type GoogleLoginReq struct {
	IDToken           string `json:"idToken"`
	Email             string `json:"email,omitempty"`
	FullName          string `json:"fullName,omitempty"`
	DeviceFingerprint string `json:"deviceFingerprint"`
	DeviceName        string `json:"deviceName,omitempty"`
	Platform          string `json:"platform,omitempty"`
	OsVersion         string `json:"osVersion,omitempty"`
}

type ForgotPasswordReq struct {
	Identifier   string `json:"identifier"` // Email or Phone number
	AppSignature string `json:"appSignature,omitempty"`
}

type ResetPasswordReq struct {
	PreAuthToken string `json:"preAuthToken"`
	OTPCode      string `json:"otpCode"`
	NewPassword  string `json:"newPassword"`
}

type PinSetupReq struct {
	PIN string `json:"pin"`
}

type PinVerifyReq struct {
	PIN string `json:"pin"`
}

type AuthResp struct {
	Token            string `json:"token,omitempty"`
	SessionID        string `json:"sessionId,omitempty"`
	User             *User  `json:"user,omitempty"`
	RequiresMFA      bool   `json:"requiresMfa,omitempty"`
	PreAuthToken     string `json:"preAuthToken,omitempty"`
	MaskedPhone      string `json:"maskedPhone,omitempty"`
	RequiresPinSetup bool   `json:"requiresPinSetup"`
	RefreshToken     string `json:"refreshToken,omitempty"`
}

// Tracker Management Requests
type RegisterTrackerReq struct {
	DeviceUUID   string `json:"deviceUuid"`
	SerialNumber string `json:"serialNumber"`
	Name         string `json:"name"`
	LaptopModel  string `json:"laptopModel"`
	AssetTag     string `json:"assetTag"`
	Secret       string `json:"secret"`
}

type EnrollDeviceReq struct {
	DeviceUUID     string `json:"deviceUuid"`
	SerialNumber   string `json:"serialNumber"`
	Name           string `json:"name"`
	LaptopModel    string `json:"laptopModel"`
	AssetTag       string `json:"assetTag"`
	Secret         string `json:"secret,omitempty"`
	AssignedUserID string `json:"assignedUserId,omitempty"`
}

type EnrollDeviceResp struct {
	Device      Device `json:"device"`
	Secret      string `json:"secret"`
	PairingCode string `json:"pairingCode,omitempty"`
}

type UserBindDeviceReq struct {
	Identifier string `json:"identifier"` // assetTag, serialNumber, or deviceUuid
	Secret     string `json:"secret"`     // verification pairing secret
}

type UpdateTrackerReq struct {
	Name        *string `json:"name"`
	LaptopModel *string `json:"laptopModel"`
	AssetTag    *string `json:"assetTag"`
	Status      string  `json:"status"`
}

type BindDeviceReq struct {
	UserID    string `json:"userId"`
	UserEmail string `json:"userEmail,omitempty"`
}

type AdminAssignDeviceReq struct {
	UserID    string `json:"userId"`
	UserEmail string `json:"userEmail,omitempty"`
}
