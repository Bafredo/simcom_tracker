package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/identity"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGoogleRejectsFakeProof(t *testing.T) {
	h := NewAuthHandler(&config.Config{GoogleClientID: "client", JWTSecret: "test-secret"}, database.NewMemoryStorage(), nil, websocket.NewHub())
	for _, token := range []string{"", "mock_token", "google_id_token"} {
		body, _ := json.Marshal(models.GoogleLoginReq{IDToken: token, Email: "admin@example.com"})
		r := httptest.NewRequest("POST", "/auth/google", bytes.NewReader(body))
		w := httptest.NewRecorder()
		h.GoogleLogin(w, r)
		if w.Code != 401 {
			t.Fatalf("fake token %q: %d", token, w.Code)
		}
	}
}
func TestConcurrentSessionsAndRevocation(t *testing.T) {
	db := database.NewMemoryStorage()
	u, e := db.CreateUser("owner@test.invalid", "hash", "Owner", "user")
	if e != nil {
		t.Fatal(e)
	}
	db.ActivateUser(u.ID)
	u, _ = db.GetUserByID(u.ID)
	cfg := &config.Config{JWTSecret: "test-signing-secret"}
	h := NewAuthHandler(cfg, db, nil, websocket.NewHub())
	var tokens []string
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.completeLogin(w, u, "", "Test client", "", "")
		var res models.AuthResp
		if e = json.Unmarshal(w.Body.Bytes(), &res); e != nil {
			t.Fatal(e)
		}
		tokens = append(tokens, res.Token)
	}
	for _, token := range tokens {
		if _, _, _, e = middleware.ValidateToken(cfg, db, token); e != nil {
			t.Fatal(e)
		}
	}
	if e = db.RevokeAllSessions(u.ID); e != nil {
		t.Fatal(e)
	}
	for _, token := range tokens {
		if _, _, _, e = middleware.ValidateToken(cfg, db, token); e == nil {
			t.Fatal("revoked token accepted")
		}
	}
}
func TestWSTicketOneUse(t *testing.T) {
	tickets.Store("ticket", wsTicket{Token: "access", Expires: time.Now().Add(time.Minute)})
	if ConsumeWSTicket("ticket") != "access" || ConsumeWSTicket("ticket") != "" {
		t.Fatal("ticket reused")
	}
}

func TestBrowserRefreshRequiresOriginAndRotates(t *testing.T) {
	db := database.NewMemoryStorage()
	u, e := db.CreateUser("browser@test.invalid", "hash", "Owner", "user")
	if e != nil {
		t.Fatal(e)
	}
	db.ActivateUser(u.ID)
	u, _ = db.GetUserByID(u.ID)
	h := NewAuthHandler(&config.Config{JWTSecret: "signing-secret", Production: true, CORSAllowedOrigins: "https://app.test.invalid"}, db, nil, websocket.NewHub())
	login := httptest.NewRecorder()
	h.completeLogin(login, u, "", "Browser", "web", "")
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure {
		t.Fatal("browser refresh cookie not protected")
	}
	refresh := func(origin, client string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/auth/refresh", bytes.NewBufferString("{}"))
		r.AddCookie(cookies[0])
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Simcomtrack-Client", client)
		w := httptest.NewRecorder()
		h.Refresh(w, r)
		return w
	}
	if refresh("https://evil.test.invalid", "web").Code != 403 || refresh("https://app.test.invalid", "").Code != 403 {
		t.Fatal("CSRF proof accepted")
	}
	w := refresh("https://app.test.invalid", "web")
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var res models.AuthResp
	if json.Unmarshal(w.Body.Bytes(), &res) != nil || res.Token == "" || res.RefreshToken != "" {
		t.Fatal("browser refresh leaked credential")
	}
	if refresh("https://app.test.invalid", "web").Code != 401 {
		t.Fatal("refresh credential replay accepted")
	}
}

func TestAdminPasswordResetInvalidatesAllChallenges(t *testing.T) {
	db := database.NewMemoryStorage()
	u, e := db.CreateUser("reset-regression@test.invalid", "hash", "Owner", "user")
	if e != nil {
		t.Fatal(e)
	}
	for _, purpose := range []string{"PASSWORD_RESET", "MFA_LOGIN"} {
		if _, e = db.CreateOTP(&u.ID, "254700000001", "123456", purpose, purpose, 5); e != nil {
			t.Fatal(e)
		}
	}
	h := NewAuthHandler(&config.Config{JWTSecret: "test"}, db, nil, websocket.NewHub())
	r := httptest.NewRequest("POST", "/auth/admin/users/"+u.ID+"/password", bytes.NewBufferString(`{"password":"Replacement-password-2026"}`))
	r.SetPathValue("id", u.ID)
	w := httptest.NewRecorder()
	h.AdminResetPassword(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, purpose := range []string{"PASSWORD_RESET", "MFA_LOGIN"} {
		if ok, _, _ := db.ConsumeOTP(purpose, "123456", purpose); ok {
			t.Fatalf("%s challenge survived administrative password reset", purpose)
		}
	}
}

type mockTestMailer struct {
	sentEmail string
	sentCode  string
	sentChan  chan struct{}
}

func (m *mockTestMailer) SendPasswordReset(ctx context.Context, recipient, code string) error {
	m.sentEmail = recipient
	m.sentCode = code
	if m.sentChan != nil {
		select {
		case m.sentChan <- struct{}{}:
		default:
		}
	}
	return nil
}

func (m *mockTestMailer) SendMFAVerification(ctx context.Context, recipient, fullName, code string) error {
	m.sentEmail = recipient
	m.sentCode = code
	if m.sentChan != nil {
		select {
		case m.sentChan <- struct{}{}:
		default:
		}
	}
	return nil
}

func (m *mockTestMailer) SendAccountActivation(ctx context.Context, recipient, fullName, token, code string) error {
	m.sentEmail = recipient
	m.sentCode = code
	if m.sentChan != nil {
		select {
		case m.sentChan <- struct{}{}:
		default:
		}
	}
	return nil
}

func (m *mockTestMailer) SendAccountActivatedConfirmation(ctx context.Context, recipient, fullName string) error {
	return nil
}

func (m *mockTestMailer) SendPasswordChangedAlert(ctx context.Context, recipient, fullName string) error {
	return nil
}

func (m *mockTestMailer) SendPINChangedAlert(ctx context.Context, recipient, fullName string) error {
	return nil
}

func (m *mockTestMailer) SendDeviceSecurityAlert(ctx context.Context, recipient, fullName, deviceName, serial, action, actor string) error {
	return nil
}

func (m *mockTestMailer) SendDeviceTransferNotice(ctx context.Context, recipient, fullName, deviceName, serial, assetTag string) error {
	return nil
}

func (m *mockTestMailer) SendBatteryAlert(ctx context.Context, recipient, fullName, deviceName, serial string, battery int) error {
	return nil
}

type mockTestGoogleVerifier struct {
	claims *identity.GoogleClaims
	err    error
}

func (m *mockTestGoogleVerifier) Verify(ctx context.Context, idToken, clientID string) (*identity.GoogleClaims, error) {
	return m.claims, m.err
}

func TestGoogleUserCanSetPasswordAndUseBothAuthMethods(t *testing.T) {
	db := database.NewMemoryStorage()
	cfg := &config.Config{JWTSecret: "test-secret-32-chars-minimum-needed", GoogleClientID: "google-test-client-id"}
	h := NewAuthHandler(cfg, db, nil, websocket.NewHub())

	mailer := &mockTestMailer{sentChan: make(chan struct{}, 1)}
	h.mailer = mailer

	googleVerifier := &mockTestGoogleVerifier{
		claims: &identity.GoogleClaims{
			Email:         "pilot@example.com",
			EmailVerified: true,
			Name:          "Pilot Test",
			RegisteredClaims: jwt.RegisteredClaims{
				Subject: "google-sub-123456",
			},
		},
	}
	h.google = googleVerifier

	// 1. User signs in with Google for the first time -> creates account (inactive pending verification)
	gReq, _ := json.Marshal(models.GoogleLoginReq{IDToken: "valid-token"})
	gRec := httptest.NewRecorder()
	h.GoogleLogin(gRec, httptest.NewRequest("POST", "/auth/google", bytes.NewReader(gReq)))
	if gRec.Code != 403 {
		t.Fatalf("expected 403 requiresActivation on initial google registration, got: %d: %s", gRec.Code, gRec.Body.String())
	}

	// Drain activation email sent on account creation
	select {
	case <-mailer.sentChan:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for activation email")
	}

	user, err := db.GetUserByEmail("pilot@example.com")
	if err != nil || user == nil {
		t.Fatalf("user was not created in db: %v", err)
	}
	if user.GoogleID != "google-sub-123456" {
		t.Fatalf("expected google_id to be stored, got: %s", user.GoogleID)
	}
	if user.IsActive {
		t.Fatal("expected newly registered account to be inactive initially")
	}

	// Activate using the code delivered to the verified Google account's email.
	activation, _ := json.Marshal(map[string]string{"email": user.Email, "code": mailer.sentCode})
	activationResponse := httptest.NewRecorder()
	h.ActivateAccount(activationResponse, httptest.NewRequest("POST", "/auth/activate", bytes.NewReader(activation)))
	if activationResponse.Code != 200 {
		t.Fatalf("activation failed: %d %s", activationResponse.Code, activationResponse.Body.String())
	}
	// 2. User forgot password -> requests recovery via email
	fReq, _ := json.Marshal(models.ForgotPasswordReq{Identifier: "pilot@example.com"})
	fRec := httptest.NewRecorder()
	h.ForgotPassword(fRec, httptest.NewRequest("POST", "/auth/password/forgot", bytes.NewReader(fReq)))
	if fRec.Code != 200 {
		t.Fatalf("forgot password failed: %d: %s", fRec.Code, fRec.Body.String())
	}

	var fResp map[string]string
	if err := json.Unmarshal(fRec.Body.Bytes(), &fResp); err != nil {
		t.Fatalf("unmarshal forgot password response: %v", err)
	}
	preAuthToken := fResp["preAuthToken"]
	if preAuthToken == "" {
		t.Fatal("expected preAuthToken in forgot password response")
	}

	// Wait for async mailer
	select {
	case <-mailer.sentChan:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for mailer to send OTP")
	}

	if mailer.sentEmail != "pilot@example.com" {
		t.Fatalf("expected recipient pilot@example.com, got: %s", mailer.sentEmail)
	}
	if len(mailer.sentCode) != 6 {
		t.Fatalf("expected 6-digit code, got: %s", mailer.sentCode)
	}

	// 3. Set a password without changing the linked Google identity or account status.
	rReq, _ := json.Marshal(models.ResetPasswordReq{
		PreAuthToken: preAuthToken,
		OTPCode:      mailer.sentCode,
		NewPassword:  "SecurePassword123!",
	})
	rRec := httptest.NewRecorder()
	h.ResetPassword(rRec, httptest.NewRequest("POST", "/auth/password/reset", bytes.NewReader(rReq)))
	if rRec.Code != 200 {
		t.Fatalf("reset password failed: %d: %s", rRec.Code, rRec.Body.String())
	}

	// 4. User logs in with Email + Password -> now active, must succeed!
	lReq, _ := json.Marshal(models.LoginReq{
		Email:    "pilot@example.com",
		Password: "SecurePassword123!",
	})
	lRec := httptest.NewRecorder()
	h.Login(lRec, httptest.NewRequest("POST", "/auth/login", bytes.NewReader(lReq)))
	if lRec.Code != 200 {
		t.Fatalf("login with newly set password failed: %d: %s", lRec.Code, lRec.Body.String())
	}

	// 5. User logs in again with Google -> MUST still succeed and identify same user!
	gRec2 := httptest.NewRecorder()
	h.GoogleLogin(gRec2, httptest.NewRequest("POST", "/auth/google", bytes.NewReader(gReq)))
	if gRec2.Code != 200 {
		t.Fatalf("subsequent google login failed: %d: %s", gRec2.Code, gRec2.Body.String())
	}

	var gResp models.AuthResp
	if err := json.Unmarshal(gRec2.Body.Bytes(), &gResp); err != nil {
		t.Fatalf("unmarshal google login response: %v", err)
	}
	if gResp.User.ID != user.ID {
		t.Fatalf("expected same user ID %s, got: %s", user.ID, gResp.User.ID)
	}

	dbUser2, err := db.GetUserByEmail("pilot@example.com")
	if err != nil || dbUser2 == nil {
		t.Fatalf("failed to reload user from db: %v", err)
	}
	if dbUser2.GoogleID != "google-sub-123456" {
		t.Fatalf("google_id was lost or modified: %s", dbUser2.GoogleID)
	}
	if !dbUser2.IsActive {
		t.Fatal("expected user to be active after reset")
	}
}

func TestAccountRegistrationActivationAndLoginFlow(t *testing.T) {
	db := database.NewMemoryStorage()
	cfg := &config.Config{JWTSecret: "test-secret-32-chars-minimum-needed"}
	h := NewAuthHandler(cfg, db, nil, websocket.NewHub())

	mailer := &mockTestMailer{sentChan: make(chan struct{}, 1)}
	h.mailer = mailer

	// 1. Register new user
	regReq, _ := json.Marshal(models.RegisterReq{
		Email:    "newrecruit@example.com",
		FullName: "New Recruit",
		Password: "InitialPassword123!",
	})
	regRec := httptest.NewRecorder()
	h.Register(regRec, httptest.NewRequest("POST", "/auth/register", bytes.NewReader(regReq)))
	if regRec.Code != 201 {
		t.Fatalf("registration failed: %d: %s", regRec.Code, regRec.Body.String())
	}

	user, err := db.GetUserByEmail("newrecruit@example.com")
	if err != nil || user == nil {
		t.Fatal("user record not found")
	}
	if user.IsActive {
		t.Fatal("expected newly registered account to be inactive")
	}

	// 2. Try logging in before activation -> must fail with 403 Forbidden
	loginReq, _ := json.Marshal(models.LoginReq{
		Email:    "newrecruit@example.com",
		Password: "InitialPassword123!",
	})
	loginRec := httptest.NewRecorder()
	h.Login(loginRec, httptest.NewRequest("POST", "/auth/login", bytes.NewReader(loginReq)))
	if loginRec.Code != 403 {
		t.Fatalf("expected 403 forbidden on inactive account login, got %d", loginRec.Code)
	}

	// Wait for activation email
	select {
	case <-mailer.sentChan:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for activation email")
	}

	// 3. User clicks activation link in email
	// Find the OTP token
	var token string
	for tok, o := range db.GetOTPsForTesting() {
		if o.Purpose == "ACCOUNT_ACTIVATION" && o.UserID != nil && *o.UserID == user.ID {
			token = tok
			break
		}
	}
	if token == "" {
		t.Fatal("activation OTP record not found in db")
	}

	actRec := httptest.NewRecorder()
	h.ActivateAccountLink(actRec, httptest.NewRequest("GET", "/auth/activate?token="+token, nil))
	if actRec.Code != 200 {
		t.Fatalf("activation link failed: %d: %s", actRec.Code, actRec.Body.String())
	}

	// Mail scanners visiting GET must not activate the account.
	beforeConfirmation, _ := db.GetUserByID(user.ID)
	if beforeConfirmation.IsActive {
		t.Fatal("GET consumed activation proof")
	}
	confirmation := httptest.NewRecorder()
	h.ActivateAccountLink(confirmation, httptest.NewRequest("POST", "/activate?token="+token, nil))
	if confirmation.Code != 200 {
		t.Fatalf("confirmation failed: %d", confirmation.Code)
	}
	// 4. Try logging in after activation -> must succeed!
	loginRec2 := httptest.NewRecorder()
	h.Login(loginRec2, httptest.NewRequest("POST", "/auth/login", bytes.NewReader(loginReq)))
	if loginRec2.Code != 200 {
		t.Fatalf("login after activation failed: %d: %s", loginRec2.Code, loginRec2.Body.String())
	}
}
