package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"net/http/httptest"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
	"strings"
	"testing"
	"time"
)

func TestWhitespaceNeverAuthorizesRecoveryOrMFA(t *testing.T) {
	for _, purpose := range []string{"PASSWORD_RESET", "MFA_LOGIN"} {
		db := database.NewMemoryStorage()
		u, _ := db.CreateUser("whitespace"+purpose+"@test.invalid", "original", "User", "user")
		db.SetUserActive(u.ID, true)
		token := strings.Repeat("c", 64)
		db.CreateOTP(&u.ID, "", "123456", purpose, token, 5)
		h := NewAuthHandler(&config.Config{}, db, nil, nil)
		data, _ := json.Marshal(map[string]string{"preAuthToken": token, "otpCode": " \t ", "newPassword": "Replacement-password-2026"})
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/auth", bytes.NewReader(data))
		if purpose == "PASSWORD_RESET" {
			h.ResetPassword(w, r)
		} else {
			h.MFAVerify(w, r)
		}
		if w.Code != 400 {
			t.Fatalf("%s whitespace: %d", purpose, w.Code)
		}
		after, _ := db.GetUserByID(u.ID)
		if after.PasswordHash != "original" {
			t.Fatal("password changed")
		}
	}
}
func TestActivationValidationDoesNotConsumeProof(t *testing.T) {
	db := database.NewMemoryStorage()
	u, _ := db.CreateUser("optional-password@test.invalid", "original", "User", "user")
	token := strings.Repeat("d", 64)
	db.CreateOTP(&u.ID, "", "123456", "ACCOUNT_ACTIVATION", token, 5)
	h := NewAuthHandler(&config.Config{}, db, nil, nil)
	for _, password := range []string{"short", "A-valid-password-2026"} {
		data, _ := json.Marshal(map[string]string{"email": u.Email, "code": "123456", "password": password})
		w := httptest.NewRecorder()
		h.ActivateAccount(w, httptest.NewRequest("POST", "/auth/activate", bytes.NewReader(data)))
		after, _ := db.GetUserByID(u.ID)
		if password == "short" {
			if w.Code != 400 || after.IsActive {
				t.Fatal("invalid password changed state")
			}
		} else if w.Code != 200 || !after.IsActive || bcrypt.CompareHashAndPassword([]byte(after.PasswordHash), []byte(password)) != nil {
			t.Fatalf("atomic activation failed: %d", w.Code)
		}
	}
}
func TestEmailMFADoesNotVerifyRecoveryPhone(t *testing.T) {
	db := database.NewMemoryStorage()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Login-password-2026"), bcrypt.MinCost)
	u, _ := db.CreateUserWithPhone("email-mfa@test.invalid", string(hash), "User", "user", "254700000001")
	db.SetUserActive(u.ID, true)
	h := NewAuthHandler(&config.Config{JWTSecret: "test-secret"}, db, nil, websocket.NewHub())
	mailer := &mockTestMailer{}
	h.mailer = mailer
	data, _ := json.Marshal(models.LoginReq{Email: u.Email, Password: "Login-password-2026"})
	w := httptest.NewRecorder()
	h.Login(w, httptest.NewRequest("POST", "/login", bytes.NewReader(data)))
	var challenge models.AuthResp
	json.Unmarshal(w.Body.Bytes(), &challenge)
	if !challenge.RequiresMFA {
		t.Fatalf("MFA not required: %d %s", w.Code, w.Body.String())
	}
	data, _ = json.Marshal(models.MFAVerifyReq{PreAuthToken: challenge.PreAuthToken, OTPCode: mailer.sentCode})
	w = httptest.NewRecorder()
	h.MFAVerify(w, httptest.NewRequest("POST", "/verify", bytes.NewReader(data)))
	after, _ := db.GetUserByID(u.ID)
	if w.Code != 200 || after.PhoneVerified {
		t.Fatalf("email proof verified phone: %d", w.Code)
	}
}

type failingActivationMailer struct{ mockTestMailer }

func (*failingActivationMailer) SendAccountActivation(context.Context, string, string, string, string) error {
	return errors.New("simulated delivery outage")
}
func TestActivationDeliveryFailureCanBeRetried(t *testing.T) {
	db := database.NewMemoryStorage()
	h := NewAuthHandler(&config.Config{}, db, nil, nil)
	h.mailer = &failingActivationMailer{}
	data := []byte(`{"email":"retry@test.invalid","fullName":"User","password":"Login-password-2026"}`)
	w := httptest.NewRecorder()
	h.Register(w, httptest.NewRequest("POST", "/register", bytes.NewReader(data)))
	if w.Code != 503 {
		t.Fatalf("delivery failure concealed: %d", w.Code)
	}
	u, _ := db.GetUserByEmail("retry@test.invalid")
	for _, o := range db.GetOTPsForTesting() {
		if o.UserID != nil && *o.UserID == u.ID && !o.Consumed {
			t.Fatal("undelivered challenge remains valid")
		}
	}
	h.mailer = &mockTestMailer{}
	w = httptest.NewRecorder()
	h.ResendActivation(w, httptest.NewRequest("POST", "/resend", bytes.NewBufferString(`{"email":"retry@test.invalid"}`)))
	if w.Code != 200 {
		t.Fatalf("retry failed: %d", w.Code)
	}
}
func TestDisabledAccountCannotRequestRecovery(t *testing.T) {
	db := database.NewMemoryStorage()
	u, _ := db.CreateUser("suspended@test.invalid", "hash", "User", "user")
	db.SetUserActive(u.ID, false)
	h := NewAuthHandler(&config.Config{}, db, nil, nil)
	mailer := &mockTestMailer{sentChan: make(chan struct{}, 2)}
	h.mailer = mailer
	for _, handler := range []func(){func() {
		h.ForgotPassword(httptest.NewRecorder(), httptest.NewRequest("POST", "/forgot", bytes.NewBufferString(`{"identifier":"suspended@test.invalid"}`)))
	}, func() {
		h.ResendActivation(httptest.NewRecorder(), httptest.NewRequest("POST", "/resend", bytes.NewBufferString(`{"email":"suspended@test.invalid"}`)))
	}} {
		handler()
	}
	select {
	case <-mailer.sentChan:
		t.Fatal("disabled account received self-activation proof")
	case <-time.After(20 * time.Millisecond):
	}
}

type activationUnavailableStorage struct{ database.Storage }

func (activationUnavailableStorage) CompleteActivation(string, string, string, string) (string, error) {
	return "", errors.New("database unavailable")
}
func TestActivationOutageIsRetryable(t *testing.T) {
	h := NewAuthHandler(&config.Config{}, activationUnavailableStorage{database.NewMemoryStorage()}, nil, nil)
	w := httptest.NewRecorder()
	h.ActivateAccount(w, httptest.NewRequest("POST", "/activate", bytes.NewBufferString(`{"email":"owner@test.invalid","code":"123456"}`)))
	if w.Code != 503 {
		t.Fatalf("outage presented as invalid proof: %d", w.Code)
	}
}
