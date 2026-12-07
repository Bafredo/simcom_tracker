package mqtt

import (
	"context"
	"errors"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/email"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
	"testing"
	"time"
)

type captureBatteryMailer struct {
	email.SystemMailer
	sent chan int
	fail bool
}

func (m *captureBatteryMailer) SendBatteryAlert(_ context.Context, _, _, _, _ string, battery int) error {
	m.sent <- battery
	if m.fail {
		return errors.New("temporary failure")
	}
	return nil
}
func TestMQTTBatteryZeroAndDeliveryRetry(t *testing.T) {
	db := database.NewMemoryStorage()
	u, _ := db.CreateUser("battery@test.invalid", "hash", "Owner", "user")
	d, e := db.CreateDevice("battery-device", "battery-serial", "Device", "", "", "secret", u.ID)
	if e != nil {
		t.Fatal(e)
	}
	s := &MQTTService{storage: db, hub: websocket.NewHub()}
	mailer := &captureBatteryMailer{sent: make(chan int, 4), fail: true}
	s.SetMailer(mailer)
	payload := &models.TelemetryPayload{DeviceID: d.DeviceUUID, Secret: d.Secret, Battery: 0, Latitude: 0, Longitude: 36, Signal: -70}
	if e = s.ProcessTelemetry(payload); e != nil {
		t.Fatal(e)
	}
	select {
	case value := <-mailer.sent:
		if value != 0 {
			t.Fatal("zero was lost")
		}
	case <-time.After(time.Second):
		t.Fatal("MQTT ingestion did not trigger alert")
	}
	// Wait for the worker to finish recording the failed delivery before advancing its clock.
	deadline := time.Now().Add(time.Second)
	for {
		s.alerts.mu.Lock()
		ready := len(s.alerts.slots) == 0
		s.alerts.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	key := d.ID + ":" + u.ID
	s.alerts.mu.Lock()
	next := s.alerts.next[key]
	if time.Until(next) > 2*time.Minute {
		t.Fatal("failure suppressed alert for six hours")
	}
	s.alerts.next[key] = time.Now().Add(-time.Second)
	s.alerts.mu.Unlock()
	mailer.fail = false
	if e = s.ProcessTelemetry(payload); e != nil {
		t.Fatal(e)
	}
	select {
	case <-mailer.sent:
	case <-time.After(time.Second):
		t.Fatal("failed notification not retried")
	}
	if e = s.ProcessTelemetry(payload); e != nil {
		t.Fatal(e)
	}
	select {
	case <-mailer.sent:
		t.Fatal("successful notification duplicated")
	case <-time.After(20 * time.Millisecond):
	}
}
