package identity

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestGoogleSignatureClaimsCacheAndRotation(t *testing.T) {
	first, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	second, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	var requests atomic.Int32
	active := "one"
	current := first
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Cache-Control", "max-age=3600")
		json.NewEncoder(w).Encode(map[string]interface{}{"keys": []interface{}{map[string]string{"kid": active, "alg": "RS256", "kty": "RSA", "use": "sig", "n": base64.RawURLEncoding.EncodeToString(current.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(current.E)).Bytes())}}})
	}))
	defer server.Close()
	verifier := NewGoogleVerifier()
	verifier.endpoint = server.URL
	verifier.client = server.Client()
	sign := func(key *rsa.PrivateKey, kid, issuer, aud string, verified bool, expiry time.Time) string {
		claims := GoogleClaims{RegisteredClaims: jwt.RegisteredClaims{Issuer: issuer, Subject: "google-stable-subject", Audience: jwt.ClaimStrings{aud}, ExpiresAt: jwt.NewNumericDate(expiry)}, Email: "owner@example.test", EmailVerified: verified, Name: "Owner"}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = kid
		raw, e := token.SignedString(key)
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	good := sign(first, "one", "https://accounts.google.com", "configured-client", true, time.Now().Add(time.Hour))
	for i := 0; i < 2; i++ {
		claims, e := verifier.Verify(context.Background(), good, "configured-client")
		if e != nil || claims.Subject != "google-stable-subject" {
			t.Fatal(e)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("signing keys were not cached")
	}
	for _, raw := range []string{sign(second, "one", "https://accounts.google.com", "configured-client", true, time.Now().Add(time.Hour)), sign(first, "one", "https://evil.invalid", "configured-client", true, time.Now().Add(time.Hour)), sign(first, "one", "https://accounts.google.com", "other-client", true, time.Now().Add(time.Hour)), sign(first, "one", "https://accounts.google.com", "configured-client", false, time.Now().Add(time.Hour)), sign(first, "one", "https://accounts.google.com", "configured-client", true, time.Now().Add(-time.Hour))} {
		if _, e := verifier.Verify(context.Background(), raw, "configured-client"); e == nil {
			t.Fatal("invalid provider token accepted")
		}
	}
	active = "two"
	current = second
	verifier.mu.Lock()
	verifier.lastFetch = time.Now().Add(-2 * time.Minute)
	verifier.expires = time.Now().Add(-time.Second)
	verifier.mu.Unlock()
	rotated := sign(second, "two", "accounts.google.com", "configured-client", true, time.Now().Add(time.Hour))
	if _, e = verifier.Verify(context.Background(), rotated, "configured-client"); e != nil {
		t.Fatal(e)
	}
	if requests.Load() != 2 {
		t.Fatal("rotated keys were not fetched")
	}
}
