package database

import (
	"fmt"
	"simcomtrack/backend/internal/models"
	"testing"
	"time"
)

func stringPtr(s string) *string { return &s }
func TestReleaseSecurityAndTransactions(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := fmt.Sprint(time.Now().UnixNano())
			a, e := db.CreateUserWithPhone("secure-a"+suffix+"@test.invalid", "hash", "Owner A", "user", "254700000001")
			if e != nil {
				t.Fatal(e)
			}
			b, e := db.CreateUser("secure-b"+suffix+"@test.invalid", "hash", "Owner B", "user")
			if e != nil {
				t.Fatal(e)
			}
			if e = db.MarkPhoneVerified(a.ID); e != nil {
				t.Fatal(e)
			}
			old, e := db.GetUserByID(a.ID)
			if e != nil {
				t.Fatal(e)
			}
			otp, e := db.CreateOTP(&a.ID, a.PhoneNumber, "123456", "PASSWORD_RESET", "reset"+suffix, 5)
			if e != nil {
				t.Fatal(e)
			}
			if e = db.ResetCredentials(a.ID, "replacement"); e != nil {
				t.Fatal(e)
			}
			if ok, _, _ := db.ConsumeOTP(otp.PreAuthToken, "123456", "PASSWORD_RESET"); ok {
				t.Fatal("old recovery challenge survived")
			}
			if e = db.ResetCredentialsWithProof(a.ID, "stale", old.AuthVersion); e == nil {
				t.Fatal("in-flight stale recovery overwrote reset")
			}
			if e = db.CreateSession(&Session{ID: "stale" + suffix, UserID: a.ID, AuthVersion: old.AuthVersion, RefreshHash: "unused" + suffix, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); e == nil {
				t.Fatal("stale password login created a new session")
			}
			updated, e := db.UpdateUser(a.ID, a.FullName, a.Email, "254700000002", "user")
			if e != nil {
				t.Fatal(e)
			}
			if updated.PhoneVerified {
				t.Fatal("changed phone remained verified")
			}
			if _, e = db.UpdateUser(a.ID, a.FullName, b.Email, "", "user"); e == nil {
				t.Fatal("duplicate email overwrote account")
			}
			d, e := db.CreateDevice("atomic"+suffix, "serial"+suffix, "Original", "Old model", "tag", "secret", "")
			if e != nil {
				t.Fatal(e)
			}
			if _, e = db.UpdateAdminDevice(d.ID, AdminDeviceUpdate{Name: stringPtr("Changed"), Status: "INVALID", AssignedUserID: a.ID}); e == nil {
				t.Fatal("invalid edit succeeded")
			}
			before, e := db.GetDeviceByID(d.ID)
			if e != nil || before.OwnerID != nil || before.Name != "Original" {
				t.Fatal("failed edit changed device")
			}
			assigned, e := db.UpdateAdminDevice(d.ID, AdminDeviceUpdate{Name: stringPtr("Assigned"), LaptopModel: stringPtr(""), AssignedUserID: a.ID, Status: "UNASSIGNED"})
			if e != nil {
				t.Fatal(e)
			}
			if assigned.OwnerID == nil || *assigned.OwnerID != a.ID || assigned.Status != "ACTIVE" || assigned.LaptopModel != "" {
				t.Fatalf("assignment/edit not coherent: %+v", assigned)
			}
			empty := ""
			if _, e = db.UpdateAuthorized(d.ID, a.ID, "user", nil, &empty, &empty, ""); e != nil {
				t.Fatal(e)
			}
			metadata, e := db.GetDeviceByID(d.ID)
			if e != nil || metadata.AssetTag != "" || metadata.LaptopModel != "" {
				t.Fatal("owner could not clear metadata")
			}
			currentUser, e := db.GetUserByID(a.ID)
			if e != nil {
				t.Fatal(e)
			}
			if e = db.RevokeAllSessions(a.ID); e != nil {
				t.Fatal(e)
			}
			if e = db.CreateSession(&Session{ID: "revoked" + suffix, UserID: a.ID, AuthVersion: currentUser.AuthVersion, RefreshHash: "revoked" + suffix, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); e == nil {
				t.Fatal("in-flight login bypassed global revocation")
			}
			if e = db.DeleteUser(a.ID); e != nil {
				t.Fatal(e)
			}
			detached, e := db.GetDeviceByID(d.ID)
			if e != nil || detached.OwnerID != nil || detached.Status != "UNASSIGNED" {
				t.Fatal("deletion did not detach device")
			}
		})
	}
}
func TestCommandLifecycle(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := fmt.Sprint(time.Now().UnixNano())
			a, e := db.CreateUser("command"+suffix+"@test.invalid", "hash", "Owner", "user")
			if e != nil {
				t.Fatal(e)
			}
			d, e := db.CreateDevice("cmd"+suffix, "serial"+suffix, "Tracker", "", "", "secret", a.ID)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = db.QueueLock(d.ID, a.ID, "user", "unsupported"+suffix, true); e != ErrUnsupported {
				t.Fatalf("unsupported command accepted: %v", e)
			}
			if e = db.SetLockCapability(d.ID, true); e != nil {
				t.Fatal(e)
			}
			if _, e = db.QueueLock(d.ID, "someone-else", "user", "forbidden"+suffix, true); e != ErrForbidden {
				t.Fatal("another owner queued command")
			}
			c, e := db.QueueLock(d.ID, a.ID, "user", "pending"+suffix, true)
			if e != nil {
				t.Fatal(e)
			}
			current, _ := db.GetDeviceByID(d.ID)
			if current.Locked {
				t.Fatal("queue changed confirmed hardware state")
			}
			pending, e := db.PendingCommands()
			if e != nil || len(pending) < 1 {
				t.Fatal("pending command not durable")
			}
			no := false
			yes := true
			if _, e = db.AcknowledgeCommand(d.ID, c.ID, "SUCCEEDED", &no); e == nil {
				t.Fatal("mismatching hardware state accepted")
			}
			if e = db.MarkCommandSent(c.ID, true); e != nil {
				t.Fatal(e)
			}
			if _, e = db.AcknowledgeCommand(d.ID, c.ID, "SUCCEEDED", &yes); e != nil {
				t.Fatal(e)
			}
			if _, e = db.AcknowledgeCommand(d.ID, c.ID, "SUCCEEDED", &yes); e != nil {
				t.Fatal("duplicate acknowledgement not idempotent")
			}
			current, _ = db.GetDeviceByID(d.ID)
			if !current.Locked {
				t.Fatal("confirmed state not saved")
			}
			stale, e := db.QueueLock(d.ID, a.ID, "user", "cancel"+suffix, false)
			if e != nil {
				t.Fatal(e)
			}
			if e = db.UnbindDevice(d.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = db.AcknowledgeCommand(d.ID, stale.ID, "SUCCEEDED", &no); e == nil {
				t.Fatal("old owner command acknowledged after removal")
			}
			list, e := db.ListDeviceCommands(d.ID)
			if e != nil {
				t.Fatal(e)
			}
			found := false
			for _, v := range list {
				if v.ID == stale.ID && v.Status == "CANCELLED" {
					found = true
				}
			}
			if !found {
				t.Fatal("pending command not canceled")
			}
		})
	}
}
func TestHistoryPaginationAndSnapshots(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := fmt.Sprint(time.Now().UnixNano())
			u, e := db.CreateUser("history"+suffix+"@test.invalid", "hash", "Owner", "user")
			if e != nil {
				t.Fatal(e)
			}
			d, e := db.CreateDevice("history"+suffix, "history-serial"+suffix, "Tracker", "", "", "secret", u.ID)
			if e != nil {
				t.Fatal(e)
			}
			from := time.Now().Add(time.Second)
			for i := 0; i < 23; i++ {
				l := &models.Location{DeviceID: d.ID, DeviceUUID: d.DeviceUUID, Latitude: 1, Longitude: 2, Timestamp: from.Add(time.Duration(i) * time.Second)}
				if e = db.SaveLocation(l); e != nil {
					t.Fatal(e)
				}
			}
			after := time.Time{}
			id := int64(0)
			seen := map[int64]bool{}
			for {
				page, e := db.HistoryPage(d.ID, from, from.Add(time.Hour), after, id, 7, nil)
				if e != nil {
					t.Fatal(e)
				}
				if len(page) == 0 {
					break
				}
				for _, l := range page {
					if seen[l.ID] {
						t.Fatal("duplicate position across pages")
					}
					seen[l.ID] = true
				}
				last := page[len(page)-1]
				after, id = last.Timestamp, last.ID
			}
			if len(seen) != 23 {
				t.Fatalf("history count %d", len(seen))
			}
			snapshots, e := db.DeviceSnapshots(u.ID, false)
			if e != nil {
				t.Fatal(e)
			}
			if len(snapshots) != 1 || snapshots[0].LatestLocation == nil {
				t.Fatalf("missing owner snapshot: %+v", snapshots)
			}
			others, e := db.DeviceSnapshots("not-owner", false)
			if e != nil || len(others) != 0 {
				t.Fatal("snapshot leaked another owner's device")
			}
		})
	}
}

func TestBoundedMemoryHistoryPreservesLatestDuringReplay(t *testing.T) {
	db := NewMemoryStorage()
	d, e := db.CreateDevice("bounded", "bounded-serial", "Tracker", "", "", "secret", "")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	for i := 0; i < 10000; i++ {
		if e = db.SaveLocation(&models.Location{DeviceID: d.ID, DeviceUUID: d.DeviceUUID, Timestamp: now.Add(time.Duration(i) * time.Second), Latitude: float64(i) / 1000}); e != nil {
			t.Fatal(e)
		}
	}
	for i := 1; i <= 3; i++ {
		if e = db.SaveLocation(&models.Location{DeviceID: d.ID, DeviceUUID: d.DeviceUUID, Timestamp: now.Add(-time.Duration(i) * time.Second)}); e != nil {
			t.Fatal(e)
		}
	}
	latest, e := db.GetLatestLocation(d.ID)
	if e != nil || latest.Latitude != 9.999 {
		t.Fatalf("delayed replay evicted newest fix: %+v %v", latest, e)
	}
	history, e := db.GetLocationHistory(d.ID, now.Add(-time.Hour), now.Add(4*time.Hour))
	if e != nil || len(history) != 10000 {
		t.Fatal("history bound changed")
	}
}
