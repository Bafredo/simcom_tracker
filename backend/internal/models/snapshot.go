package models

import "time"

type DeviceSnapshot struct {
	Device
	LatestLocation *Location      `json:"latestLocation,omitempty"`
	LastSeenAt     *time.Time     `json:"lastSeenAt,omitempty"`
	Battery        *int           `json:"battery,omitempty"`
	Signal         *int           `json:"signal,omitempty"`
	LockSupported  bool           `json:"lockSupported"`
	LatestCommand  *DeviceCommand `json:"latestCommand,omitempty"`
}
