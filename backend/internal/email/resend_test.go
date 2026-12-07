package email

import (
	"context"
	"testing"
)

func TestResendMailerValidation(t *testing.T) {
	m := NewResendMailer("", "")
	if err := m.Validate(); err == nil {
		t.Fatal("expected error with empty api key and sender")
	}

	m2 := NewResendMailer("test-api-key", "info@rupra.co.ke")
	if err := m2.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if m2.from != "SIMCOMTRACK <info@rupra.co.ke>" {
		t.Fatalf("expected formatted sender, got: %s", m2.from)
	}

	// Invalid recipient
	if err := m2.SendPasswordReset(context.Background(), "invalid-email", "123456"); err == nil {
		t.Fatal("expected error for invalid email recipient")
	}

	// Invalid code
	if err := m2.SendPasswordReset(context.Background(), "user@example.com", "123"); err == nil {
		t.Fatal("expected error for non 6-digit code")
	}
	if err := m2.SendPasswordReset(context.Background(), "user@example.com", "12a456"); err == nil {
		t.Fatal("expected error for non-numeric code")
	}
}
