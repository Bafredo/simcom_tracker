package database

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestActivationAndRecoveryBoundaries(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := time.Now().Format("150405.000000000")
			u, e := db.CreateUser("activation"+suffix+"@test.invalid", "original", "User", "user")
			if e != nil {
				t.Fatal(e)
			}
			token := strings.Repeat("a", 32) + suffix
			if _, e = db.CreateOTP(&u.ID, "", "123456", "ACCOUNT_ACTIVATION", token, 5); e != nil {
				t.Fatal(e)
			}
			if _, e = db.CompleteActivation("", "654321", u.Email, "replacement"); e == nil {
				t.Fatal("wrong code accepted")
			}
			var wins atomic.Int32
			var wg sync.WaitGroup
			for i := 0; i < 4; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if _, e := db.CompleteActivation("", "123456", u.Email, "replacement"); e == nil {
						wins.Add(1)
					}
				}()
			}
			wg.Wait()
			if wins.Load() != 1 {
				t.Fatalf("activation winners=%d", wins.Load())
			}
			after, e := db.GetUserByID(u.ID)
			if e != nil || !after.IsActive || after.PasswordHash != "replacement" {
				t.Fatalf("activation not atomic: %+v %v", after, e)
			}
			if _, e = db.CompleteActivation(token, "", "", ""); e == nil {
				t.Fatal("activation replay accepted")
			}
			for _, purpose := range []string{"PASSWORD_RESET", "MFA_LOGIN"} {
				challenge := token + purpose
				db.CreateOTP(&u.ID, "", "123456", purpose, challenge, 5)
				for _, code := range []string{"", " ", "000000"} {
					if ok, _, _ := db.ConsumeOTP(challenge, code, purpose); ok {
						t.Fatalf("invalid %s code %q accepted", purpose, code)
					}
				}
			}
			if e = db.SetUserActive(u.ID, false); e != nil {
				t.Fatal(e)
			}
			disabled, _ := db.GetUserByID(u.ID)
			if e = db.ResetCredentialsWithProof(u.ID, "attacker", disabled.AuthVersion); e == nil {
				t.Fatal("disabled account reset")
			}
			db.CreateOTP(&u.ID, "", "123456", "ACCOUNT_ACTIVATION", token+"disabled", 5)
			if _, e = db.CompleteActivation(token+"disabled", "", "", ""); e == nil {
				t.Fatal("disabled account activated")
			}
		})
	}
}

func TestActivationAttemptsAndCredentialChanges(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := time.Now().Format("150405.000000000")
			u, e := db.CreateUser("attempt"+suffix+"@test.invalid", "original", "User", "user")
			if e != nil {
				t.Fatal(e)
			}
			token := strings.Repeat("b", 32) + suffix
			db.CreateOTP(&u.ID, "", "123456", "ACCOUNT_ACTIVATION", token, 5)
			for i := 0; i < 10; i++ {
				if _, e = db.CompleteActivation("", "000000", u.Email, ""); e == nil {
					t.Fatal("wrong proof accepted")
				}
			}
			if _, e = db.CompleteActivation(token, "123456", "", ""); e == nil {
				t.Fatal("exhausted proof accepted")
			}
			db.CreateOTP(&u.ID, "", "123456", "ACCOUNT_ACTIVATION", token+"new", 5)
			if e = db.ResetCredentials(u.ID, "new-password"); e != nil {
				t.Fatal(e)
			}
			after, _ := db.GetUserByID(u.ID)
			if after.IsActive {
				t.Fatal("recovery activated pending account")
			}
			if _, e = db.CompleteActivation(token+"new", "", "", ""); e == nil {
				t.Fatal("stale activation accepted")
			}
		})
	}
}

func TestSharedRecoveryPhoneRequiresEmail(t *testing.T) {
	for name, db := range testStores(t) {
		t.Run(name, func(t *testing.T) {
			suffix := time.Now().Format("150405.000000000")
			phone := "254" + time.Now().Format("150405000")
			for _, prefix := range []string{"first", "second"} {
				u, e := db.CreateUserWithPhone(prefix+suffix+"@test.invalid", "hash", "User", "user", phone)
				if e != nil {
					t.Fatal(e)
				}
				if e = db.SetUserActive(u.ID, true); e != nil {
					t.Fatal(e)
				}
				u, _ = db.GetUserByID(u.ID)
				if e = db.MarkPhoneVerifiedWithProof(u.ID, phone, u.AuthVersion); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := db.GetUserByPhone(phone); e == nil {
				t.Fatal("shared phone selected an arbitrary user")
			}
		})
	}
}
