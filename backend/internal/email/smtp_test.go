package email

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSMTPRejectsUntrustedCertificateAndHonorsCancellation(t *testing.T) {
	// This HTTPS server intentionally never sends an SMTP greeting. A trusted
	// connection must still be interrupted by the caller's delivery deadline.
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(server.URL, "https://"))
	mailer := &SMTP{Host: host, Port: port, From: "sender@test.invalid", Mode: "tls"}
	if e := mailer.SendPasswordReset(context.Background(), "owner@test.invalid", "123456"); e == nil || !strings.Contains(e.Error(), "TLS verification") {
		t.Fatalf("untrusted certificate accepted: %v", e)
	}
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	mailer.tlsConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
		start := time.Now()
		e := mailer.SendPasswordReset(ctx, "owner@test.invalid", "123456")
		cancel()
		if e == nil || time.Since(start) > time.Second {
			t.Fatalf("SMTP ignored cancellation: %v", e)
		}
	}
}
