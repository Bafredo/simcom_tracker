package models

import "time"

type DeviceCommand struct {
	ID               string     `json:"id"`
	DeviceID         string     `json:"deviceId"`
	DeviceUUID       string     `json:"deviceUuid"`
	RequestedBy      string     `json:"-"`
	DesiredLocked    bool       `json:"desiredLocked"`
	Status           string     `json:"status"`
	Attempts         int        `json:"attempts"`
	OwnerID          *string    `json:"-"`
	OwnershipStarted *time.Time `json:"-"`
	NextAttemptAt    time.Time  `json:"-"`
	ExpiresAt        time.Time  `json:"expiresAt"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	DeviceSecret      string     `json:"-"`
	CurrentOwnerID    *string    `json:"-"`
	CurrentOwnedSince *time.Time `json:"-"`
}
type CommandAck struct {
	DeviceID  string `json:"deviceId"`
	Secret    string `json:"secret"`
	CommandID string `json:"commandId"`
	Status    string `json:"status"`
	Locked    *bool  `json:"locked"`
}
type AuditEvent struct {
	ID        string    `json:"id"`
	ActorID   string    `json:"actorId"`
	Action    string    `json:"action"`
	TargetID  string    `json:"targetId"`
	RequestID string    `json:"requestId"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}
