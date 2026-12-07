package middleware

import (
	"net/http/httptest"
	"testing"
)

func TestForwardedIdentityRequiresTrustedPeer(t *testing.T) {
	if e := ConfigureTrustedProxies("10.42.0.0/24"); e != nil {
		t.Fatal(e)
	}
	defer ConfigureTrustedProxies("")
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Real-IP", "203.0.113.7")
	r.Header.Set("X-Forwarded-For", "203.0.113.8")
	r.RemoteAddr = "198.51.100.4:1234"
	if GetClientIP(r) != "198.51.100.4" {
		t.Fatal("untrusted forwarding headers accepted")
	}
	r.RemoteAddr = "10.42.0.4:1234"
	if GetClientIP(r) != "203.0.113.7" {
		t.Fatal("trusted proxy ignored")
	}
	r.Header.Set("X-Real-IP", "invalid")
	if GetClientIP(r) != "10.42.0.4" {
		t.Fatal("malformed forwarded IP accepted")
	}
}
