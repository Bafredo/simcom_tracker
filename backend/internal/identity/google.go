// Package identity verifies provider signatures locally with bounded, rotating key caches.
package identity

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type GoogleClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}
type GoogleVerifier struct {
	mu                 sync.Mutex
	keys               map[string]*rsa.PublicKey
	expires, lastFetch time.Time
	client             *http.Client
	endpoint           string
}

func NewGoogleVerifier() *GoogleVerifier {
	return &GoogleVerifier{client: &http.Client{Timeout: 5 * time.Second}, endpoint: "https://www.googleapis.com/oauth2/v3/certs"}
}
func (v *GoogleVerifier) Verify(ctx context.Context, raw, audience string) (*GoogleClaims, error) {
	if len(raw) > 16384 || audience == "" {
		return nil, errors.New("invalid identity")
	}
	claims := &GoogleClaims{}
	token, e := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (interface{}, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" || len(kid) > 200 {
			return nil, errors.New("invalid key identity")
		}
		return v.key(ctx, kid)
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(30*time.Second))
	if e != nil || !token.Valid {
		return nil, errors.New("invalid Google proof")
	}
	if claims.Issuer != "accounts.google.com" && claims.Issuer != "https://accounts.google.com" || claims.Subject == "" || !claims.EmailVerified || claims.Email == "" {
		return nil, errors.New("invalid Google identity")
	}
	return claims, nil
}
func (v *GoogleVerifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now()
	if key := v.keys[kid]; key != nil && now.Before(v.expires) {
		return key, nil
	}
	if now.Sub(v.lastFetch) < time.Minute {
		return nil, errors.New("unknown or unavailable signing key")
	}
	v.lastFetch = now
	req, e := http.NewRequestWithContext(ctx, "GET", v.endpoint, nil)
	if e != nil {
		return nil, e
	}
	response, e := v.client.Do(req)
	if e != nil {
		return nil, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("key service status %d", response.StatusCode)
	}
	var document struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Alg string `json:"alg"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if e = json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&document); e != nil {
		return nil, e
	}
	keys := map[string]*rsa.PublicKey{}
	for _, key := range document.Keys {
		if key.Kty != "RSA" || key.Alg != "RS256" || key.Use != "sig" {
			continue
		}
		modulus, e := base64.RawURLEncoding.DecodeString(key.N)
		if e != nil {
			continue
		}
		exp, e := base64.RawURLEncoding.DecodeString(key.E)
		if e != nil || len(exp) > 4 {
			continue
		}
		n := new(big.Int).SetBytes(modulus)
		exponent := new(big.Int).SetBytes(exp).Int64()
		if n.BitLen() < 2048 || n.BitLen() > 8192 || exponent < 3 || exponent > 2147483647 || exponent%2 == 0 {
			continue
		}
		keys[key.Kid] = &rsa.PublicKey{N: n, E: int(exponent)}
	}
	if len(keys) == 0 {
		return nil, errors.New("key service returned no usable keys")
	}
	ttl := time.Hour
	for _, part := range strings.Split(response.Header.Get("Cache-Control"), ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "max-age=") {
			seconds, e := strconv.Atoi(strings.TrimPrefix(part, "max-age="))
			if e == nil && seconds >= 0 {
				ttl = time.Duration(seconds) * time.Second
			}
		}
	}
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}
	v.keys = keys
	v.expires = now.Add(ttl)
	key := keys[kid]
	if key == nil {
		return nil, errors.New("unknown signing key")
	}
	return key, nil
}
