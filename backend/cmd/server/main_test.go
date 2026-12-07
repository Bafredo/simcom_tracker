package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpaqueOriginLimitedToBearerActivationConfirmation(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	handler := corsMiddleware(next, "https://app.test.invalid")
	for _, tc := range []struct {
		method, path, origin string
		want                 int
	}{
		{"POST", "/activate", "null", 204},
		{"POST", "/track/activate", "null", 204},
		{"GET", "/activate", "null", 403},
		{"POST", "/api/v1/auth/activate", "null", 403},
		{"POST", "/api/v1/auth/refresh", "null", 403},
		{"POST", "/activate", "https://evil.test.invalid", 403},
		{"POST", "/activate", "https://app.test.invalid", 204},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s %s origin=%s got %d want %d", tc.method, tc.path, tc.origin, w.Code, tc.want)
		}
		if tc.origin == "null" && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("opaque origin granted credentialed CORS")
		}
	}
}
