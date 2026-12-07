package database

import (
	"database/sql"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testStores(t *testing.T) map[string]Storage {
	t.Helper()
	stores := map[string]Storage{"memory": NewMemoryStorage()}
	if dsn := os.Getenv("SIMCOMTRACK_TEST_DSN"); dsn != "" {
		db, e := sql.Open("postgres", dsn)
		if e != nil {
			t.Fatal(e)
		}
		p := &PostgresStorage{db: db}
		if e = p.Migrate(); e != nil {
			t.Fatal(e)
		}
		stores["postgres"] = p
		t.Cleanup(func() { db.Close() })
	}
	return stores
}
func TestOwnershipOTPAndSessions(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := time.Now().Format("150405.000000000")
			a, e := db.CreateUser("a"+suffix+"@test.invalid", "hash", "A", "user")
			if e != nil {
				t.Fatal(e)
			}
			b, e := db.CreateUser("b"+suffix+"@test.invalid", "hash", "B", "user")
			if e != nil {
				t.Fatal(e)
			}
			d, e := db.EnrollInventory("uuid"+suffix, "serial"+suffix, "Tracker", "", "", "random-secret", "", "one-time", time.Now().Add(time.Hour))
			if e != nil {
				t.Fatal(e)
			}
			var wins atomic.Int32
			var wg sync.WaitGroup
			for _, u := range []string{a.ID, b.ID} {
				wg.Add(1)
				go func(u string) {
					defer wg.Done()
					if db.ClaimPairing(d.ID, "one-time", u) == nil {
						wins.Add(1)
					}
				}(u)
			}
			wg.Wait()
			if wins.Load() != 1 {
				t.Fatalf("pairing wins=%d", wins.Load())
			}
			claimed, e := db.GetDeviceByID(d.ID)
			if e != nil {
				t.Fatal(e)
			}
			tr, e := db.CreateTransfer(d.ID, *claimed.OwnerID, "transfer"+suffix, 15)
			if e != nil {
				t.Fatal(e)
			}
			wins.Store(0)
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if db.CompleteTransfer(tr.ID, b.ID) == nil {
						wins.Add(1)
					}
				}()
			}
			wg.Wait()
			if wins.Load() != 1 {
				t.Fatalf("transfer wins=%d", wins.Load())
			}
			stale, e := db.CreateTransfer(d.ID, b.ID, "stale"+suffix, 15)
			if e != nil {
				t.Fatal(e)
			}
			if e = db.CancelTransferAuthorized(d.ID, a.ID, "user"); e == nil {
				t.Fatal("former owner canceled another owner's transfer")
			}
			if got, e := db.GetTransferByToken("stale" + suffix); e != nil || got.Status != "PENDING" {
				t.Fatal("unauthorized cancellation changed transfer")
			}
			if e = db.UnbindDevice(d.ID); e != nil {
				t.Fatal(e)
			}
			if e = db.CompleteTransfer(stale.ID, a.ID); e == nil {
				t.Fatal("stale token reclaimed device")
			}
			otp, e := db.CreateOTP(&a.ID, "254700000001", "123456", "PASSWORD_RESET", "otp"+suffix, 5)
			if e != nil {
				t.Fatal(e)
			}
			if ok, _, _ := db.ConsumeOTP(otp.PreAuthToken, "123456", "MFA_LOGIN"); ok {
				t.Fatal("wrong OTP purpose accepted")
			}
			wins.Store(0)
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if ok, _, _ := db.ConsumeOTP(otp.PreAuthToken, "123456", "PASSWORD_RESET"); ok {
						wins.Add(1)
					}
				}()
			}
			wg.Wait()
			if wins.Load() != 1 {
				t.Fatalf("OTP wins=%d", wins.Load())
			}
			for _, id := range []string{"phone" + suffix, "web" + suffix} {
				if e = db.CreateSession(&Session{ID: id, UserID: a.ID, RefreshHash: hashToken(id), CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); e != nil {
					t.Fatal(e)
				}
			}
			if _, e = db.RotateRefresh("phone"+suffix, "rotated"+suffix); e != nil {
				t.Fatal(e)
			}
			if _, e = db.RotateRefresh("phone"+suffix, "replay"+suffix); e == nil {
				t.Fatal("refresh replay accepted")
			}
			if e = db.RevokeSession(a.ID, "phone"+suffix); e != nil {
				t.Fatal(e)
			}
			if _, e = db.GetSession("web" + suffix); e != nil {
				t.Fatal("revoking phone revoked web")
			}
			if _, e = db.GetSession("phone" + suffix); e == nil {
				t.Fatal("revoked session accepted")
			}
		})
	}
}
