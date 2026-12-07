package database

import (
	"fmt"
	"simcomtrack/backend/internal/models"
	"testing"
	"time"
)

// Run explicitly with -bench; this is a reproducible local profile, not a production SLO.
func BenchmarkFleetSnapshot1000(b *testing.B) {
	db := NewMemoryStorage()
	u, e := db.CreateUser("bench@test.invalid", "hash", "Owner", "user")
	if e != nil {
		b.Fatal(e)
	}
	for i := 0; i < 1000; i++ {
		d, e := db.CreateDevice(fmt.Sprint("bench", i), fmt.Sprint("serial", i), "Tracker", "", "", "secret", u.ID)
		if e != nil {
			b.Fatal(e)
		}
		if e = db.SaveLocation(&models.Location{DeviceID: d.ID, DeviceUUID: d.DeviceUUID, Latitude: 0, Longitude: 36, Timestamp: time.Now()}); e != nil {
			b.Fatal(e)
		}
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, e := db.DeviceSnapshots(u.ID, false)
		if e != nil {
			b.Fatal(e)
		}
	}
}
