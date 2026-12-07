package mqtt

import (
	"context"
	"log"
	"simcomtrack/backend/internal/email"
	"simcomtrack/backend/internal/models"
	"sync"
	"time"
)

type batteryNotifications struct {
	mu     sync.Mutex
	mailer email.SystemMailer
	slots  chan struct{}
	next   map[string]time.Time
}

func (s *MQTTService) SetMailer(m email.SystemMailer) {
	s.alerts.mu.Lock()
	defer s.alerts.mu.Unlock()
	s.alerts.mailer = m
}

// Both HTTP and MQTT enter ProcessTelemetry, so the alert policy has one implementation.
// Failed deliveries retry on the next heartbeat after one minute; success suppresses for six hours.
func (s *MQTTService) batteryAlert(device *models.Device, battery int) {
	if battery > 15 || device.OwnerID == nil {
		return
	}
	ownerID := *device.OwnerID
	key := device.ID + ":" + ownerID
	s.alerts.mu.Lock()
	mailer := s.alerts.mailer
	if mailer == nil {
		s.alerts.mu.Unlock()
		return
	}
	if s.alerts.next == nil {
		s.alerts.next = make(map[string]time.Time)
		s.alerts.slots = make(chan struct{}, 8)
	}
	now := time.Now()
	if now.Before(s.alerts.next[key]) {
		s.alerts.mu.Unlock()
		return
	}
	if len(s.alerts.next) >= 10000 {
		for k, until := range s.alerts.next {
			if now.After(until) {
				delete(s.alerts.next, k)
			}
		}
		if len(s.alerts.next) >= 10000 {
			s.alerts.mu.Unlock()
			return
		}
	}
	select {
	case s.alerts.slots <- struct{}{}:
	default:
		s.alerts.mu.Unlock()
		return
	}
	s.alerts.next[key] = now.Add(6 * time.Hour)
	s.alerts.mu.Unlock()
	go func() {
		defer func() { <-s.alerts.slots }()
		success := false
		defer func() {
			if !success {
				s.alerts.mu.Lock()
				s.alerts.next[key] = time.Now().Add(time.Minute)
				s.alerts.mu.Unlock()
			}
		}()
		current, e := s.storage.GetDeviceByID(device.ID)
		if e != nil || !sameOwnership(current.OwnerID, device.OwnerID, current.OwnedSince, device.OwnedSince) {
			return
		}
		owner, e := s.storage.GetUserByID(ownerID)
		if e != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if e = mailer.SendBatteryAlert(ctx, owner.Email, owner.FullName, current.Name, current.SerialNumber, battery); e != nil {
			log.Print("Battery notification delivery failed; retry scheduled")
			return
		}
		success = true
	}()
}
