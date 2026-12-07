package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type rateBucket struct {
	mu         sync.Mutex
	timestamps []time.Time
}

type RateLimiter struct {
	size    atomic.Int64
	buckets sync.Map // key -> *rateBucket
}

var GlobalRateLimiter = NewRateLimiter()

func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{}
	go rl.cleanupRoutine(10 * time.Minute)
	return rl
}

func (rl *RateLimiter) cleanupRoutine(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		rl.buckets.Range(func(key, value interface{}) bool {
			bucket := value.(*rateBucket)
			bucket.mu.Lock()
			// Keep only timestamps within 30 minutes
			var valid []time.Time
			for _, t := range bucket.timestamps {
				if now.Sub(t) < 30*time.Minute {
					valid = append(valid, t)
				}
			}
			if len(valid) == 0 {
				bucket.mu.Unlock()
				if _, deleted := rl.buckets.LoadAndDelete(key); deleted {
					rl.size.Add(-1)
				}
			} else {
				bucket.timestamps = valid
				bucket.mu.Unlock()
			}
			return true
		})
	}
}

// Allow checks if the given key is allowed under maxRequests within the given window
func (rl *RateLimiter) Allow(key string, maxRequests int, window time.Duration) bool {
	// Forwarding headers are deliberately ignored; the TCP peer defines the IP.
	val, exists := rl.buckets.Load(key)
	if !exists {
		if rl.size.Add(1) > 50000 {
			rl.size.Add(-1)
			return false
		}
		var loaded bool
		val, loaded = rl.buckets.LoadOrStore(key, &rateBucket{})
		if loaded {
			rl.size.Add(-1)
		}
	}
	bucket := val.(*rateBucket)

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-window)

	// Filter expired timestamps
	valid := make([]time.Time, 0, len(bucket.timestamps))
	for _, t := range bucket.timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}

	if len(valid) >= maxRequests {
		bucket.timestamps = valid
		return false
	}

	bucket.timestamps = append(valid, now)
	return true
}

var trustedProxies []*net.IPNet

// ConfigureTrustedProxies must be called once, before serving requests.
func ConfigureTrustedProxies(cidrs string) error {
	trustedProxies = nil
	for _, value := range strings.Split(cidrs, ",") {
		if strings.TrimSpace(value) == "" {
			continue
		}
		_, network, err := net.ParseCIDR(strings.TrimSpace(value))
		if err != nil {
			return err
		}
		trustedProxies = append(trustedProxies, network)
	}
	return nil
}
func GetClientIP(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	peer := net.ParseIP(ip)
	for _, network := range trustedProxies {
		if network.Contains(peer) {
			if forwarded := net.ParseIP(r.Header.Get("X-Real-IP")); forwarded != nil {
				return forwarded.String()
			}
		}
	}
	return ip
}

// RateLimitMiddleware returns an HTTP middleware enforcing IP-level rate limits
func RateLimitMiddleware(maxReqs int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := GetClientIP(r)
			key := "ip:" + ip + ":" + r.URL.Path
			if !GlobalRateLimiter.Allow(key, maxReqs, window) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				json.NewEncoder(w).Encode(map[string]string{
					"error":   "RATE_LIMIT_EXCEEDED",
					"message": "Too many requests. Please slow down and try again shortly.",
				})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
