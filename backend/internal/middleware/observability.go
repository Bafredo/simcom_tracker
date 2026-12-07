package middleware

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/models"
	"strings"
	"sync/atomic"
	"time"
)

var requestCount, serverErrors, slowRequests atomic.Uint64

func requestID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic("random unavailable")
	}
	return hex.EncodeToString(b)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(b)
}
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("hijacking unavailable")
	}
	return h.Hijack()
}
func Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := requestID()
		w.Header().Set("X-Request-ID", id)
		start := time.Now()
		out := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(out, r)
		status := out.status
		if status == 0 {
			status = 200
		}
		requestCount.Add(1)
		if status >= 500 {
			serverErrors.Add(1)
		}
		if time.Since(start) > 500*time.Millisecond {
			slowRequests.Add(1)
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		slog.Info("http_request", "requestId", id, "route", route, "status", status, "durationMs", time.Since(start).Milliseconds())
	})
}
func AuditMutations(db database.Storage, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" || r.Method == "HEAD" || strings.HasSuffix(r.URL.Path, "/auth/ws-ticket") {
			next.ServeHTTP(w, r)
			return
		}
		id := requestID()
		event := models.AuditEvent{ID: id, ActorID: GetUserIDFromContext(r.Context()), Action: r.Pattern, TargetID: r.PathValue("id"), RequestID: w.Header().Get("X-Request-ID"), CreatedAt: time.Now().UTC()}
		if e := db.BeginAudit(event); e != nil {
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unable to record this operation. Please try again."})
			return
		}
		out := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(out, r)
		status := out.status
		if status == 0 {
			status = 200
		}
		if e := db.FinishAudit(id, status); e != nil {
			slog.Error("audit_outcome_unavailable", "auditId", id, "requestId", event.RequestID)
		}
	})
}
func Metrics(w http.ResponseWriter, r *http.Request) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	json.NewEncoder(w).Encode(map[string]interface{}{"requests": requestCount.Load(), "serverErrors": serverErrors.Load(), "requestsOver500ms": slowRequests.Load(), "goroutines": runtime.NumGoroutine(), "heapBytes": mem.HeapAlloc})
}
