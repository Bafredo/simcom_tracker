package email

import (
	"strings"
	"testing"
)

func TestBuildPasswordResetTemplate(t *testing.T) {
	recipient := "tester@rupra.co.ke"
	code := "482019"

	msg := BuildPasswordResetTemplate(recipient, code)

	if !strings.Contains(msg.Subject, code) {
		t.Fatalf("expected subject to contain code, got: %s", msg.Subject)
	}

	// Verify HTML version
	if !strings.Contains(msg.HTML, recipient) {
		t.Fatalf("expected HTML to contain recipient email")
	}
	if !strings.Contains(msg.HTML, code) {
		t.Fatalf("expected HTML to contain verification code")
	}
	if !strings.Contains(msg.HTML, "Dual-Mode Sign-In") {
		t.Fatalf("expected HTML to explain Dual-Mode Sign-In")
	}
	if !strings.Contains(msg.HTML, "10 minutes") {
		t.Fatalf("expected HTML to state 10 minutes expiry")
	}

	// Verify plain text version
	if !strings.Contains(msg.Text, recipient) {
		t.Fatalf("expected text to contain recipient email")
	}
	if !strings.Contains(msg.Text, code) {
		t.Fatalf("expected text to contain code")
	}
	if !strings.Contains(msg.Text, "Dual-Mode Sign-In") {
		t.Fatalf("expected text to explain Dual-Mode Sign-In coexistence")
	}
}

func TestBuildAccountActivationTemplate(t *testing.T) {
	msg := BuildAccountActivationTemplate("newbie@example.com", "New User", "secret-token-32-bytes", "991122")
	if !strings.Contains(msg.Subject, "Activate") {
		t.Fatalf("unexpected subject: %s", msg.Subject)
	}
	if !strings.Contains(msg.HTML, "secret-token-32-bytes") {
		t.Fatalf("expected activation link to contain token")
	}
	if !strings.Contains(msg.HTML, "991122") {
		t.Fatalf("expected verification code in HTML")
	}
}

func TestBuildDeviceSecurityAlertTemplate(t *testing.T) {
	msg := BuildDeviceSecurityAlertTemplate("owner@example.com", "Owner", "Laptop-01", "SN-12345", "REMOTE LOCK", "Admin")
	if !strings.Contains(msg.Subject, "REMOTE LOCK") {
		t.Fatalf("expected subject to mention command, got: %s", msg.Subject)
	}
	if !strings.Contains(msg.HTML, "SN-12345") {
		t.Fatalf("expected serial in HTML")
	}
}

func TestDynamicEmailValuesAreEscapedAndLinksUseConfiguredURL(t *testing.T) {
	name := `<a href="https://evil.invalid">Owner</a>`
	msg := BuildAccountActivationTemplate("owner@test.invalid", name, "token", "123456", "https://example.invalid/track")
	if strings.Contains(msg.HTML, name) || !strings.Contains(msg.HTML, "&lt;a") {
		t.Fatal("account name injected HTML")
	}
	if !strings.Contains(msg.HTML, "https://example.invalid/track/activate?token=token") {
		t.Fatal("public application URL ignored")
	}
	if !strings.Contains(msg.Text, name) {
		t.Fatal("plain text was unnecessarily HTML escaped")
	}
	alert := BuildDeviceSecurityAlertTemplate("owner@test.invalid", "Owner", name, "SN<1>", "LOCK", "<Admin>")
	if strings.Contains(alert.HTML, name) || strings.Contains(alert.HTML, "<Admin>") {
		t.Fatal("asset metadata injected HTML")
	}
}
