package mqtt

import (
	"encoding/json"
	"errors"
	"fmt"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
	"sync"
	"testing"
	"time"
)

func TestTelemetryCredentialsAndZeroBattery(t *testing.T) {
	db := database.NewMemoryStorage()
	d, e := db.CreateDevice("tracker", "serial", "Tracker", "", "", "unpredictable-secret", "")
	if e != nil {
		t.Fatal(e)
	}
	s := &MQTTService{storage: db, hub: websocket.NewHub()}
	var p models.TelemetryPayload
	if e = json.Unmarshal([]byte(`{"deviceId":"tracker","latitude":0,"longitude":12,"battery":0,"signal":-70}`), &p); e != nil {
		t.Fatal(e)
	}
	if e = s.ProcessTelemetry(&p); !errors.Is(e, ErrUnauthorized) {
		t.Fatal("missing secret accepted")
	}
	p.Secret = d.Secret
	if e = s.ProcessTelemetry(&p); e != nil {
		t.Fatal(e)
	}
	l, e := db.GetLatestLocation(d.ID)
	if e != nil || l.Battery != 0 || l.Latitude != 0 {
		t.Fatalf("zero values lost: %+v %v", l, e)
	}
	p.Latitude = 91
	if !errors.Is(s.ProcessTelemetry(&p), ErrInvalid) {
		t.Fatal("invalid latitude accepted")
	}
	p.Latitude = 0
	p.Timestamp = time.Now().Add(time.Hour).Unix()
	if !errors.Is(s.ProcessTelemetry(&p), ErrInvalid) {
		t.Fatal("future fix accepted")
	}
	p.Timestamp = 0
	no := false
	p.HasFix = &no
	p.Latitude = 42
	if e = s.ProcessTelemetry(&p); e != nil {
		t.Fatal(e)
	}
	l, _ = db.GetLatestLocation(d.ID)
	if l.Latitude != 0 {
		t.Fatal("no-fix heartbeat created a position")
	}
}

type unavailableStorage struct{ database.Storage }

func (unavailableStorage) SaveLocation(*models.Location) error {
	return errors.New("simulated persistence outage")
}
func TestPersistenceFailureIsNotAccepted(t *testing.T) {
	db := database.NewMemoryStorage()
	d, e := db.CreateDevice("failure", "failure-serial", "Tracker", "", "", "secret", "")
	if e != nil {
		t.Fatal(e)
	}
	s := &MQTTService{storage: unavailableStorage{db}, hub: websocket.NewHub()}
	if e = s.ProcessTelemetry(&models.TelemetryPayload{DeviceID: d.DeviceUUID, Secret: d.Secret, Latitude: 1, Longitude: 36, Signal: -70}); e == nil {
		t.Fatal("failed persistence was acknowledged")
	}
	if _, e = db.GetLatestLocation(d.ID); e == nil {
		t.Fatal("failed location became visible")
	}
}

func TestConcurrentTelemetryBurstAndDelayedReplay(t *testing.T) {
	db := database.NewMemoryStorage()
	service := &MQTTService{storage: db, hub: websocket.NewHub()}
	const devices = 20
	const observations = 100
	ids := make([]string, devices)
	for i := 0; i < devices; i++ {
		d, e := db.CreateDevice(fmt.Sprintf("burst-%d", i), fmt.Sprintf("burst-serial-%d", i), "Tracker", "", "", "secret", "")
		if e != nil {
			t.Fatal(e)
		}
		ids[i] = d.ID
	}
	base := time.Now().Unix() - observations
	var wg sync.WaitGroup
	failures := make(chan error, devices)
	for i := 0; i < devices; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < observations; j++ {
				p := &models.TelemetryPayload{DeviceID: fmt.Sprintf("burst-%d", i), Secret: "secret", Latitude: float64(j) / 10, Longitude: 36, Signal: -70, Timestamp: base + int64(j)}
				if e := service.ProcessTelemetry(p); e != nil {
					failures <- e
					return
				}
			}
			if e := service.ProcessTelemetry(&models.TelemetryPayload{DeviceID: fmt.Sprintf("burst-%d", i), Secret: "secret", Latitude: 0, Longitude: 0, Signal: -70, Timestamp: base}); e != nil {
				failures <- e
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		t.Fatal(e)
	}
	for _, id := range ids {
		latest, e := db.GetLatestLocation(id)
		if e != nil || latest.Latitude != 9.9 {
			t.Fatalf("burst/replay regressed latest location: %+v %v", latest, e)
		}
	}
}
