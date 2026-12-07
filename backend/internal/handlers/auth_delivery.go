package handlers

import (
	"context"
	"fmt"
	"log"
	"simcomtrack/backend/internal/models"
	"strings"
	"time"
)

func validOTPCode(code string) bool { return len(code) == 6 && strings.Trim(code, "0123456789") == "" }
func otpUserKey(o *models.OTPVerification) string {
	if o.UserID == nil {
		return "unknown"
	}
	return *o.UserID
}
func maskedDestination(u *models.User, phone string) string {
	if phone == "" {
		return maskEmail(u.Email)
	}
	return maskPhoneNumber(phone)
}

func (h *AuthHandler) deliverMFA(ctx context.Context, u *models.User, code, signature string) (string, error) {
	select {
	case h.deliverySlots <- struct{}{}:
		defer func() { <-h.deliverySlots }()
	default:
		return "", fmt.Errorf("delivery busy")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if h.smsClient != nil && h.smsClient.IsConfigured() && u.PhoneNumber != "" {
		if e := h.smsClient.SendOTPContext(ctx, u.PhoneNumber, code, signature); e == nil {
			return u.PhoneNumber, nil
		}
		log.Print("SMS verification unavailable; attempting email fallback")
	}
	if h.mailer == nil {
		return "", fmt.Errorf("delivery unavailable")
	}
	if e := h.mailer.SendMFAVerification(ctx, u.Email, u.FullName, code); e != nil {
		return "", fmt.Errorf("email delivery failed")
	}
	return "", nil
}
func (h *AuthHandler) sendActivation(ctx context.Context, u *models.User) error {
	if h.mailer == nil || u.Disabled || u.IsActive {
		return fmt.Errorf("activation unavailable")
	}
	select {
	case h.deliverySlots <- struct{}{}:
		defer func() { <-h.deliverySlots }()
	default:
		return fmt.Errorf("delivery busy")
	}
	token, code := generateSecureToken(32), generateNumericOTP(6)
	if _, e := h.storage.CreateOTP(&u.ID, "", code, "ACCOUNT_ACTIVATION", token, 24*60, u.AuthVersion); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if e := h.mailer.SendAccountActivation(ctx, u.Email, u.FullName, token, code); e != nil {
		if invalidate := h.storage.InvalidateOTP(token); invalidate != nil {
			log.Print("Unable to invalidate undelivered activation challenge")
		}
		return fmt.Errorf("activation delivery failed")
	}
	return nil
}

// Notifications are best effort, bounded, timed and observable without logging recipient PII.
func (h *AuthHandler) notify(send func(context.Context) error) {
	sendNotification(h.deliverySlots, send)
}
func sendNotification(slots chan struct{}, send func(context.Context) error) {
	select {
	case slots <- struct{}{}:
	default:
		log.Print("Notification delivery busy")
		return
	}
	go func() {
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if e := send(ctx); e != nil {
			log.Print("Notification delivery failed")
		}
	}()
}
