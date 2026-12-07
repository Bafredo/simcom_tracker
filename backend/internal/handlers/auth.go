package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/email"
	"simcomtrack/backend/internal/identity"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/sms"
	"simcomtrack/backend/internal/websocket"
)

type googleProofVerifier interface {
	Verify(context.Context, string, string) (*identity.GoogleClaims, error)
}
type AuthHandler struct {
	mailer        email.SystemMailer
	deliverySlots chan struct{}

	cfg       *config.Config
	google    googleProofVerifier
	storage   database.Storage
	smsClient *sms.TextSMSClient
	hub       *websocket.Hub
}

func (h *AuthHandler) Mailer() email.SystemMailer {
	return h.mailer
}

func NewAuthHandler(cfg *config.Config, db database.Storage, smsClient *sms.TextSMSClient, hub *websocket.Hub) *AuthHandler {
	h := &AuthHandler{deliverySlots: make(chan struct{}, 8), google: identity.NewGoogleVerifier(),
		cfg:       cfg,
		storage:   db,
		smsClient: smsClient,
		hub:       hub,
	}
	if cfg.ResendAPIKey != "" {
		mailer := email.NewResendMailer(cfg.ResendAPIKey, cfg.ResendFrom)
		mailer.AppURL = cfg.PublicAppURL
		h.mailer = mailer
	} else if cfg.SMTPHost != "" {
		h.mailer = &email.SMTP{AppURL: cfg.PublicAppURL, Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom, Mode: cfg.SMTPTLSMode}
	}
	return h
}

func generateSecureToken(byteLen int) string {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		panic("secure random source unavailable")
	}
	return hex.EncodeToString(b)
}

func generateNumericOTP(length int) string {
	var otp strings.Builder
	for i := 0; i < length; i++ {
		num, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			panic("secure random source unavailable")
		} else {
			otp.WriteString(fmt.Sprintf("%d", num.Int64()))
		}
	}
	return otp.String()
}

func maskPhoneNumber(phone string) string {
	clean := strings.TrimSpace(phone)
	if len(clean) < 7 {
		return clean
	}
	prefix := clean[:4]
	suffix := clean[len(clean)-3:]
	return prefix + "****" + suffix
}

func maskEmail(email string) string {
	parts := strings.Split(strings.TrimSpace(email), "@")
	if len(parts) != 2 {
		return email
	}
	name := parts[0]
	domain := parts[1]
	if len(name) <= 2 {
		return name[:1] + "***@" + domain
	}
	return name[:2] + "***" + name[len(name)-1:] + "@" + domain
}

func (h *AuthHandler) generateJWT(userID, role, sessionID string) (string, error) {
	claims := jwt.MapClaims{
		"sub":        userID,
		"user_id":    userID,
		"role":       role,
		"session_id": sessionID,
		"exp":        time.Now().Add(15 * time.Minute).Unix(),
		"iat":        time.Now().Unix(),
		"iss":        "simcomtrack", "aud": "simcomtrack-app",
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(h.cfg.JWTSecret))
}

// Register creates a new user account
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req models.RegisterReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	address, emailErr := mail.ParseAddress(req.Email)
	if emailErr != nil || address.Address != req.Email || len(req.Password) < 10 || len(req.Password) > 72 || req.FullName == "" || len(req.FullName) > 100 {
		Error(w, `{"error":"A valid email, name, and password of 10–72 bytes are required"}`, http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		Error(w, `{"error":"Password processing failed"}`, http.StatusInternalServerError)
		return
	}

	// Security: Self-service registration is strictly limited to role 'user'.
	// Admin accounts can only be provisioned by an existing admin or system seed.
	role := "user"

	if req.PhoneNumber != "" {
		req.PhoneNumber = sms.NormalizeKenyanPhone(req.PhoneNumber)
		if len(req.PhoneNumber) != 12 || !strings.HasPrefix(req.PhoneNumber, "254") {
			Error(w, `{"error":"Enter a valid Kenyan recovery phone number"}`, 422)
			return
		}
	}
	if h.mailer == nil {
		Error(w, "Email activation is not configured", 503)
		return
	}
	user, err := h.storage.CreateUserWithPhone(req.Email, string(hash), req.FullName, role, req.PhoneNumber)
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusConflict)
		return
	}

	if err := h.sendActivation(r.Context(), user); err != nil {
		Error(w, "Account created, but activation delivery failed. Request a new activation code.", 503)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message":            "Account created successfully. An activation email has been sent to your address. Please click the activation link in the email or enter your verification code to activate your account.",
		"email":              user.Email,
		"requiresActivation": true,
	})
}

// Login validates credentials and requires MFA for accounts with a recovery phone.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req models.LoginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !middleware.GlobalRateLimiter.Allow("account-login:"+req.Email, 10, 15*time.Minute) {
		Error(w, `{"error":"Too many login attempts"}`, 429)
		return
	}
	user, err := h.storage.GetUserByEmail(req.Email)
	if err != nil {
		Error(w, `{"error":"Invalid email or password"}`, http.StatusUnauthorized)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		Error(w, `{"error":"Invalid email or password"}`, http.StatusUnauthorized)
		return
	}

	if user.Disabled {
		Error(w, "Account access is disabled. Contact your administrator.", 403)
		return
	}
	if !user.IsActive {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]interface{}{"error": "Activate your account to continue.", "requiresActivation": true, "email": user.Email})
		return
	}

	// Fingerprints are metadata, never a substitute for MFA proof.
	fingerprint := strings.TrimSpace(req.DeviceFingerprint)
	isTrusted := false
	// If device is not trusted and user has a configured phone number -> require MFA
	if !isTrusted && user.PhoneNumber != "" {
		otpCode := generateNumericOTP(6)
		preAuthToken := generateSecureToken(32)

		destination, deliveryErr := h.deliverMFA(r.Context(), user, otpCode, req.AppSignature)
		if deliveryErr != nil {
			Error(w, "Verification delivery unavailable", 503)
			return
		}
		if _, err := h.storage.CreateOTP(&user.ID, destination, otpCode, "MFA_LOGIN", preAuthToken, 5, user.AuthVersion); err != nil {
			Error(w, "Failed to initiate verification", 503)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(models.AuthResp{
			RequiresMFA:  true,
			PreAuthToken: preAuthToken,
			MaskedPhone:  maskedDestination(user, destination),
		})
		return
	}

	// Trusted device or initial login without phone -> Complete Login
	h.completeLogin(w, user, fingerprint, req.DeviceName, req.Platform, req.OsVersion)
}

// MFAVerify handles OTP code validation for newly detected devices
func (h *AuthHandler) MFAVerify(w http.ResponseWriter, r *http.Request) {
	var req models.MFAVerifyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.OTPCode = strings.TrimSpace(req.OTPCode)
	if req.PreAuthToken == "" || !validOTPCode(req.OTPCode) {
		Error(w, `{"error":"Missing pre-auth token or OTP code"}`, http.StatusBadRequest)
		return
	}

	ok, otp, err := h.storage.ConsumeOTP(req.PreAuthToken, strings.TrimSpace(req.OTPCode), "MFA_LOGIN")
	if err != nil || !ok {
		msg := "Invalid or expired verification code"
		if err != nil {
			msg = err.Error()
		}
		Error(w, `{"error":"`+msg+`"}`, http.StatusUnauthorized)
		return
	}

	if otp.UserID == nil || *otp.UserID == "" {
		Error(w, `{"error":"Invalid OTP session"}`, http.StatusBadRequest)
		return
	}

	user, err := h.storage.GetUserByID(*otp.UserID)
	if err != nil {
		Error(w, `{"error":"User not found"}`, http.StatusNotFound)
		return
	}

	if otp.PhoneNumber != "" {
		if err := h.storage.MarkPhoneVerifiedWithProof(user.ID, otp.PhoneNumber, otp.AuthVersion); err != nil {
			Error(w, `{"error":"Verification unavailable"}`, 503)
			return
		}
	}
	fingerprint := strings.TrimSpace(req.DeviceFingerprint)
	if fingerprint != "" {
		_ = h.storage.SaveUserDevice(user.ID, fingerprint, req.DeviceName, req.Platform, req.OsVersion, req.TrustDevice)
	}

	h.completeLogin(w, user, fingerprint, req.DeviceName, req.Platform, req.OsVersion)
}

// ResendOTP handles requesting a new OTP using an active pre-auth session
func (h *AuthHandler) ResendOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PreAuthToken string `json:"preAuthToken"`
		AppSignature string `json:"appSignature,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	if req.PreAuthToken == "" {
		Error(w, `{"error":"Missing pre-auth token"}`, http.StatusBadRequest)
		return
	}

	existingOTP, err := h.storage.GetOTPByPreAuthToken(req.PreAuthToken)
	if err != nil || existingOTP.Consumed || existingOTP.Purpose != "MFA_LOGIN" || time.Now().After(existingOTP.ExpiresAt) || existingOTP.Attempts >= existingOTP.MaxAttempts {
		Error(w, `{"error":"Invalid or expired verification session"}`, http.StatusBadRequest)
		return
	}

	if time.Since(existingOTP.CreatedAt) < 30*time.Second {
		Error(w, `{"error":"Wait 30 seconds before requesting another code"}`, 429)
		return
	}
	if !middleware.GlobalRateLimiter.Allow("otp-resend:"+otpUserKey(existingOTP), 4, 15*time.Minute) {
		Error(w, `{"error":"Too many verification requests"}`, 429)
		return
	}
	if err = h.storage.InvalidateOTP(req.PreAuthToken); err != nil {
		Error(w, `{"error":"Unable to resend code"}`, 503)
		return
	}
	// Generate fresh OTP code and new pre-auth token
	otpCode := generateNumericOTP(6)
	newPreAuthToken := generateSecureToken(32)

	if existingOTP.UserID == nil {
		Error(w, "Invalid verification session", 401)
		return
	}
	user, err := h.storage.GetUserByID(*existingOTP.UserID)
	if err != nil || user.Disabled || !user.IsActive || user.AuthVersion != existingOTP.AuthVersion {
		Error(w, "Verification session changed", 401)
		return
	}
	destination, err := h.deliverMFA(r.Context(), user, otpCode, req.AppSignature)
	if err != nil {
		Error(w, "Verification delivery unavailable", 503)
		return
	}
	if _, err = h.storage.CreateOTP(existingOTP.UserID, destination, otpCode, "MFA_LOGIN", newPreAuthToken, 5, existingOTP.AuthVersion); err != nil {
		Error(w, "Unable to create verification", 503)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "preAuthToken": newPreAuthToken, "maskedPhone": maskedDestination(user, destination), "message": "A fresh verification code has been sent."})

}

// GoogleLogin handles sign in with Google
func (h *AuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	var req models.GoogleLoginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request"}`, 400)
		return
	}
	if req.IDToken == "" || req.IDToken == "google_id_token" || req.IDToken == "mock_token" {
		Error(w, `{"error":"A valid Google ID token is required"}`, 401)
		return
	}
	if h.cfg.GoogleClientID == "" {
		Error(w, `{"error":"Google sign-in is not configured"}`, 503)
		return
	}
	info, err := h.google.Verify(r.Context(), req.IDToken, h.cfg.GoogleClientID)
	if err != nil {
		Error(w, `{"error":"Unable to verify Google sign-in. Try again or use your password."}`, 401)
		return
	}
	user, err := h.storage.GetUserByGoogleID(info.Subject)
	if err != nil {
		if existing, _ := h.storage.GetUserByEmail(info.Email); existing != nil {
			Error(w, `{"error":"Use the existing sign-in method for this account"}`, 409)
			return
		}
		if h.mailer == nil {
			Error(w, "Email activation is not configured", 503)
			return
		}
		user, err = h.storage.CreateGoogleUser(strings.ToLower(info.Email), info.Name, info.Subject)
		if err != nil {
			Error(w, `{"error":"Unable to create account"}`, 503)
			return
		}
		if err := h.sendActivation(r.Context(), user); err != nil {
			Error(w, "Account created, but activation delivery failed. Request a new activation code.", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]interface{}{"error": "Activate your account to continue.", "requiresActivation": true, "email": user.Email})
		return
	}
	if err != nil {
		Error(w, `{"error":"Unable to sign in"}`, 503)
		return
	}
	if user.Disabled {
		Error(w, "Account access is disabled. Contact your administrator.", 403)
		return
	}
	if !user.IsActive {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]interface{}{"error": "Activate your account to continue.", "requiresActivation": true, "email": user.Email})
		return
	}
	h.completeLogin(w, user, req.DeviceFingerprint, req.DeviceName, req.Platform, req.OsVersion)
}

// completeLogin creates an independent revocable session.
func (h *AuthHandler) completeLogin(w http.ResponseWriter, user *models.User, fingerprint, deviceName, platform, osVersion string) {
	if user.Disabled || !user.IsActive {
		Error(w, "Account unavailable for sign-in", 403)
		return
	}
	id := generateSecureToken(32)
	refresh := generateSecureToken(32)
	hash := sha256.Sum256([]byte(refresh))
	session := &database.Session{AuthVersion: user.AuthVersion, ID: id, UserID: user.ID, RefreshHash: hex.EncodeToString(hash[:]), DeviceName: deviceName, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(30 * 24 * time.Hour)}
	if err := h.storage.CreateSession(session); err != nil {
		Error(w, `{"error":"Unable to create session"}`, 503)
		return
	}
	token, err := h.generateJWT(user.ID, user.Role, id)
	if err != nil {
		_ = h.storage.RevokeSession(user.ID, id)
		Error(w, `{"error":"Unable to create token"}`, 500)
		return
	}
	// Both native and browser sessions coexist. Browser refresh is an HttpOnly cookie.
	h.setRefreshCookie(w, refresh, 30*24*3600)
	w.Header().Set("Content-Type", "application/json")
	if platform == "web" {
		refresh = ""
	}
	json.NewEncoder(w).Encode(models.AuthResp{Token: token, RefreshToken: refresh, SessionID: id, User: user, RequiresPinSetup: !user.HasPin})
}

// ForgotPassword supports Google and password accounts without changing their identity links.
func (h *AuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req models.ForgotPasswordReq
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		Error(w, "Invalid request payload", 400)
		return
	}
	identifier := strings.TrimSpace(req.Identifier)
	if identifier == "" || len(identifier) > 255 {
		Error(w, "A valid email or recovery phone is required", 400)
		return
	}
	byEmail := strings.Contains(identifier, "@")
	if byEmail {
		address, e := mail.ParseAddress(identifier)
		if e != nil || address.Address != identifier {
			Error(w, "Enter a valid email address", 400)
			return
		}
	}
	// Configuration errors apply equally to registered and unknown identifiers.
	if byEmail && h.mailer == nil {
		Error(w, "Email recovery is not configured. Sign in with Google or use your verified recovery phone.", 503)
		return
	}
	if !byEmail && (h.smsClient == nil || !h.smsClient.IsConfigured()) && h.mailer == nil {
		Error(w, "Phone recovery is unavailable. Use your account email or sign in with Google.", 503)
		return
	}
	select {
	case h.deliverySlots <- struct{}{}:
	default:
		Error(w, "Recovery delivery is busy. Please try again shortly.", 503)
		return
	}
	queued := false
	defer func() {
		if !queued {
			<-h.deliverySlots
		}
	}()
	var user *models.User
	var e error
	if byEmail {
		user, e = h.storage.GetUserByEmail(strings.ToLower(identifier))
	} else {
		user, e = h.storage.GetUserByPhone(sms.NormalizeKenyanPhone(identifier))
	}
	token := generateSecureToken(32)
	if e == nil && user != nil && !user.Disabled && user.IsActive && (byEmail || user.PhoneVerified && user.PhoneNumber != "") && middleware.GlobalRateLimiter.Allow("account-recovery:"+user.ID, 3, 15*time.Minute) {
		code := generateNumericOTP(6)
		phone := ""
		if !byEmail {
			phone = user.PhoneNumber
		}
		if _, e = h.storage.CreateOTP(&user.ID, phone, code, "PASSWORD_RESET", token, 10, user.AuthVersion); e != nil {
			Error(w, "Recovery service unavailable. Please try again.", 503)
			return
		}
		queued = true
		go func() {
			defer func() { <-h.deliverySlots }()
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			var deliveryErr error
			if byEmail {
				deliveryErr = h.mailer.SendPasswordReset(ctx, user.Email, code)
			} else {
				smsSent := false
				if h.smsClient != nil && h.smsClient.IsConfigured() {
					if err := h.smsClient.SendOTPContext(ctx, user.PhoneNumber, code, req.AppSignature); err == nil {
						smsSent = true
					} else {
						log.Print("SMS recovery unavailable; attempting email fallback")
					}
				}
				if !smsSent && h.mailer != nil {
					deliveryErr = h.mailer.SendPasswordReset(ctx, user.Email, code)
				} else if !smsSent {
					deliveryErr = fmt.Errorf("SMS delivery failed and mailer unavailable")
				}
			}
			if deliveryErr != nil {
				_ = h.storage.InvalidateOTP(token)
				log.Print("[Auth] Recovery delivery failed; challenge invalidated")
			}
		}()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"preAuthToken": token, "message": "If an account matches, a recovery code will arrive shortly. Check your email or verified recovery phone."})
}

// ResetPassword consumes the OTP and updates the password
func (h *AuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req models.ResetPasswordReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.OTPCode = strings.TrimSpace(req.OTPCode)
	if req.PreAuthToken == "" || !validOTPCode(req.OTPCode) || len(req.NewPassword) < 10 || len(req.NewPassword) > 72 {
		Error(w, `{"error":"Valid preAuthToken, OTP code, and a password (10–72 bytes) are required"}`, http.StatusBadRequest)
		return
	}

	ok, otp, err := h.storage.ConsumeOTP(req.PreAuthToken, strings.TrimSpace(req.OTPCode), "PASSWORD_RESET")
	if err != nil || !ok {
		msg := "Invalid or expired verification code"
		if err != nil {
			msg = err.Error()
		}
		Error(w, `{"error":"`+msg+`"}`, http.StatusUnauthorized)
		return
	}

	if otp.UserID == nil || *otp.UserID == "" {
		Error(w, `{"error":"Invalid reset session"}`, http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		Error(w, `{"error":"Failed to encrypt password"}`, http.StatusInternalServerError)
		return
	}

	if err := h.storage.ResetCredentialsWithProof(*otp.UserID, string(hash), otp.AuthVersion); err != nil {
		Error(w, `{"error":"Failed to update password"}`, http.StatusInternalServerError)
		return
	}

	if h.hub != nil {
		h.hub.EvictUserPreviousSessions(*otp.UserID, "")
	}

	if u, err := h.storage.GetUserByID(*otp.UserID); err == nil && u != nil && h.mailer != nil {
		h.notify(func(ctx context.Context) error { return h.mailer.SendPasswordChangedAlert(ctx, u.Email, u.FullName) })
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Password reset successfully. You may now sign in with your new password.",
	})
}

// SetupPIN saves the user's 4-digit App Unlock PIN hash
func (h *AuthHandler) SetupPIN(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	if userID == "" {
		Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req models.PinSetupReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	cleanPin := strings.TrimSpace(req.PIN)
	if len(cleanPin) < 4 || len(cleanPin) > 6 || strings.Trim(cleanPin, "0123456789") != "" {
		Error(w, `{"error":"PIN must be between 4 and 6 digits"}`, http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cleanPin), bcrypt.DefaultCost)
	if err != nil {
		Error(w, `{"error":"Failed to process PIN"}`, http.StatusInternalServerError)
		return
	}

	if err := h.storage.SetUserPIN(userID, string(hash)); err != nil {
		Error(w, `{"error":"Failed to configure PIN"}`, http.StatusInternalServerError)
		return
	}

	if u, err := h.storage.GetUserByID(userID); err == nil && u != nil && h.mailer != nil {
		h.notify(func(ctx context.Context) error { return h.mailer.SendPINChangedAlert(ctx, u.Email, u.FullName) })
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "App unlock PIN configured successfully.",
	})
}

// ActivateAccount verifies an activation token or code, activates the account, and optionally sets credentials.
func (h *AuthHandler) ActivateAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Code     string `json:"code"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		Error(w, "Invalid request payload", 400)
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	req.Code = strings.TrimSpace(req.Code)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Token == "" && (req.Email == "" || !validOTPCode(req.Code)) || req.Code != "" && !validOTPCode(req.Code) {
		Error(w, "Provide an activation link token or email and six-digit code", 400)
		return
	}
	var passwordHash string
	if req.Password != "" {
		if len(req.Password) < 10 || len(req.Password) > 72 {
			Error(w, "Password must be 10–72 bytes", 400)
			return
		}
		hash, e := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if e != nil {
			Error(w, "Password processing failed", 500)
			return
		}
		passwordHash = string(hash)
	}
	id, e := h.storage.CompleteActivation(req.Token, req.Code, req.Email, passwordHash)
	if e != nil {
		if !errors.Is(e, database.ErrActivationProof) {
			Error(w, "Activation service unavailable. Try again shortly.", 503)
			return
		}
		Error(w, "Invalid or expired activation proof. Request a new code if needed.", 401)
		return
	}
	user, e := h.storage.GetUserByID(id)
	if e != nil {
		Error(w, "Account activated. Please sign in.", 503)
		return
	}
	if h.mailer != nil {
		h.notify(func(ctx context.Context) error {
			return h.mailer.SendAccountActivatedConfirmation(ctx, user.Email, user.FullName)
		})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "Account activated. You can now sign in."})
}

// GET links show a confirmation form; mail scanners cannot consume activation proof.
func (h *AuthHandler) ActivateAccountLink(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if len(token) != 64 {
		Error(w, "Invalid activation link", 400)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	// Tokens generated by this service contain only hex characters.
	if _, e := hex.DecodeString(token); e != nil {
		Error(w, "Invalid activation link", 400)
		return
	}
	if r.Method == http.MethodPost {
		if _, e := h.storage.CompleteActivation(token, "", "", ""); e != nil {
			if !errors.Is(e, database.ErrActivationProof) {
				w.WriteHeader(503)
				w.Write([]byte(renderActivationConfirmation("", h.cfg.PublicAppURL, false, "The activation service is unavailable. Try again shortly.")))
				return
			}
			w.WriteHeader(401)
			w.Write([]byte(renderActivationConfirmation("", h.cfg.PublicAppURL, false, "This link is expired or has already been used. Sign in, or request a new activation code.")))
			return
		}
		w.Write([]byte(renderActivationConfirmation("", h.cfg.PublicAppURL, true, "")))
		return
	}
	w.Write([]byte(renderActivationConfirmation(token, h.cfg.PublicAppURL, false, "")))
}

// ResendActivation sends a fresh activation email for an inactive user account.
func (h *AuthHandler) ResendActivation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		Error(w, `{"error":"Email is required"}`, http.StatusBadRequest)
		return
	}

	if h.mailer == nil {
		Error(w, "Email activation is not configured", 503)
		return
	}
	if !middleware.GlobalRateLimiter.Allow("activation-resend:"+email, 3, 15*time.Minute) {
		Error(w, "Too many requests. Try again later.", 429)
		return
	}
	user, err := h.storage.GetUserByEmail(email)
	if err == nil && user != nil && !user.IsActive && !user.Disabled {
		if err = h.sendActivation(r.Context(), user); err != nil {
			Error(w, "Activation delivery unavailable. Try again later.", 503)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "If an inactive account matches that email address, a new activation email has been sent.",
	})
}

// VerifyPIN verifies the user's PIN
func (h *AuthHandler) VerifyPIN(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	if userID == "" {
		Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	var req models.PinVerifyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	user, err := h.storage.GetUserByID(userID)
	if err != nil || user.PinHash == "" {
		Error(w, `{"error":"No PIN configured for this account"}`, http.StatusBadRequest)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PinHash), []byte(req.PIN)); err != nil {
		Error(w, `{"error":"Invalid PIN"}`, http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"valid":   true,
		"message": "PIN verified successfully.",
	})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	user, err := h.storage.GetUserByID(userID)
	if err != nil {
		Error(w, `{"error":"User not found"}`, http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

func (h *AuthHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	role := middleware.GetUserRoleFromContext(r.Context())
	if role != "admin" {
		Error(w, `{"error":"Forbidden: Only administrators can view user directory"}`, http.StatusForbidden)
		return
	}

	users, err := h.storage.ListUsers()
	if err != nil {
		Error(w, `{"error":"Failed to retrieve users"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(users)
}

// AdminCreateUser allows an administrator to provision any user or admin directly
func (h *AuthHandler) AdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName    string `json:"fullName"`
		Email       string `json:"email"`
		Password    string `json:"password"`
		Role        string `json:"role"`
		PhoneNumber string `json:"phoneNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Role == "" {
		req.Role = "user"
	}
	if req.Role != "admin" && req.Role != "user" {
		Error(w, `{"error":"Role must be admin or user"}`, 400)
		return
	}

	address, emailErr := mail.ParseAddress(req.Email)
	if emailErr != nil || address.Address != req.Email || len(req.Email) > 255 || req.FullName == "" || len(req.FullName) > 100 || len(req.Password) < 10 || len(req.Password) > 72 {
		Error(w, `{"error":"A valid email, full name, and password of at least 10 characters are required"}`, http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		Error(w, `{"error":"Password processing failed"}`, http.StatusInternalServerError)
		return
	}

	if req.PhoneNumber != "" {
		req.PhoneNumber = sms.NormalizeKenyanPhone(req.PhoneNumber)
		if len(req.PhoneNumber) != 12 || !strings.HasPrefix(req.PhoneNumber, "254") {
			Error(w, `{"error":"Enter a valid Kenyan phone number"}`, 400)
			return
		}
	}

	if h.mailer == nil {
		Error(w, "Email activation is not configured", 503)
		return
	}
	user, err := h.storage.CreateUserWithPhone(req.Email, string(hash), req.FullName, req.Role, req.PhoneNumber)
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusConflict)
		return
	}

	if err := h.sendActivation(r.Context(), user); err != nil {
		Error(w, "Account created, but activation delivery failed. Request a new activation code.", 503)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(user)
}

// AdminUpdateUser allows an administrator to modify full name, email, phone, role, and active status
func (h *AuthHandler) AdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if targetID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) > 0 {
			targetID = parts[len(parts)-1]
		}
	}
	if targetID == "" {
		Error(w, `{"error":"Missing user ID"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		FullName    string `json:"fullName"`
		Email       string `json:"email"`
		Role        string `json:"role"`
		PhoneNumber string `json:"phoneNumber"`
		IsActive    *bool  `json:"isActive"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Role = strings.ToLower(strings.TrimSpace(req.Role))
	if req.Role == "" {
		req.Role = "user"
	}
	if req.Role != "admin" && req.Role != "user" {
		Error(w, `{"error":"Role must be admin or user"}`, 400)
		return
	}

	address, emailErr := mail.ParseAddress(req.Email)
	if emailErr != nil || address.Address != req.Email || len(req.Email) > 255 || req.FullName == "" || len(req.FullName) > 100 {
		Error(w, `{"error":"A valid email and full name are required"}`, 400)
		return
	}
	currentAdminID := middleware.GetUserIDFromContext(r.Context())
	if currentAdminID == targetID && (req.Role != "admin" || req.IsActive != nil && !*req.IsActive) {
		Error(w, `{"error":"You cannot demote or suspend your own administrator account"}`, http.StatusBadRequest)
		return
	}

	if req.PhoneNumber != "" {
		req.PhoneNumber = sms.NormalizeKenyanPhone(req.PhoneNumber)
		if len(req.PhoneNumber) != 12 || !strings.HasPrefix(req.PhoneNumber, "254") {
			Error(w, `{"error":"Enter a valid Kenyan phone number"}`, 400)
			return
		}
	}

	var active []bool
	if req.IsActive != nil {
		active = []bool{*req.IsActive}
	}
	user, err := h.storage.UpdateUser(targetID, req.FullName, req.Email, req.PhoneNumber, req.Role, active...)
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	h.hub.EvictUserPreviousSessions(targetID, "")
	json.NewEncoder(w).Encode(user)
}

// AdminResetPassword sets a new password directly for any user and revokes their active sessions
func (h *AuthHandler) AdminResetPassword(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if targetID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 5 {
			targetID = parts[4]
		}
	}
	if targetID == "" {
		Error(w, `{"error":"Missing user ID"}`, http.StatusBadRequest)
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Password) < 10 || len(req.Password) > 72 {
		Error(w, `{"error":"Password must be at least 10 characters"}`, http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		Error(w, `{"error":"Password encryption failed"}`, http.StatusInternalServerError)
		return
	}

	if err := h.storage.ResetCredentials(targetID, string(hash)); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	// Revoke sessions so user must sign in with new password
	h.hub.EvictUserPreviousSessions(targetID, "")

	if u, err := h.storage.GetUserByID(targetID); err == nil && u != nil && h.mailer != nil {
		h.notify(func(ctx context.Context) error { return h.mailer.SendPasswordChangedAlert(ctx, u.Email, u.FullName) })
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "User password reset successfully. Active sessions revoked.",
	})
}

// AdminDeleteUser deletes a user account, unassigns their devices, and clears sessions
func (h *AuthHandler) AdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if targetID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) > 0 {
			targetID = parts[len(parts)-1]
		}
	}
	if targetID == "" {
		Error(w, `{"error":"Missing user ID"}`, http.StatusBadRequest)
		return
	}

	currentAdminID := middleware.GetUserIDFromContext(r.Context())
	if currentAdminID == targetID {
		Error(w, `{"error":"You cannot delete your own administrator account"}`, http.StatusBadRequest)
		return
	}

	if err := h.storage.DeleteUser(targetID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	h.hub.EvictUserPreviousSessions(targetID, "")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "User successfully deleted from system",
	})
}

// AdminRevokeSessions terminates all active logins for a specific user
func (h *AuthHandler) AdminRevokeSessions(w http.ResponseWriter, r *http.Request) {
	targetID := r.PathValue("id")
	if targetID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 5 {
			targetID = parts[4]
		}
	}
	if targetID == "" {
		Error(w, `{"error":"Missing user ID"}`, http.StatusBadRequest)
		return
	}

	if err := h.storage.RevokeAllSessions(targetID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	h.hub.EvictUserPreviousSessions(targetID, "")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "All user sessions successfully revoked",
	})
}
