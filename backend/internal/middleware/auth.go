package middleware

import (
	"context"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"strings"
)

type contextKey string

const (
	UserIDKey    contextKey = "userId"
	UserRoleKey  contextKey = "userRole"
	SessionIDKey contextKey = "sessionId"
)

func ValidateToken(cfg *config.Config, storage database.Storage, raw string) (string, string, string, error) {
	t, e := jwt.Parse(raw, func(t *jwt.Token) (interface{}, error) { return []byte(cfg.JWTSecret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("simcomtrack"), jwt.WithAudience("simcomtrack-app"))
	if e != nil || !t.Valid {
		return "", "", "", jwt.ErrTokenInvalidClaims
	}
	c, ok := t.Claims.(jwt.MapClaims)
	if !ok {
		return "", "", "", jwt.ErrTokenInvalidClaims
	}
	user, _ := c["sub"].(string)
	session, _ := c["session_id"].(string)
	if user == "" || session == "" {
		return "", "", "", jwt.ErrTokenInvalidClaims
	}
	role, ok, e := storage.ValidateSession(session, user)
	if e != nil {
		return "", "", "", e
	}
	if !ok {
		return "", "", "", jwt.ErrTokenInvalidClaims
	}
	return user, role, session, nil
}
func AuthMiddleware(cfg *config.Config, storage database.Storage) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			raw := ""
			if strings.HasPrefix(header, "Bearer ") {
				raw = strings.TrimPrefix(header, "Bearer ")
			}
			user, role, session, e := ValidateToken(cfg, storage, raw)
			if e != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(401)
				json.NewEncoder(w).Encode(map[string]string{"error": "SESSION_TERMINATED", "message": "Your session expired. Please sign in again."})
				return
			}
			ctx := context.WithValue(r.Context(), UserIDKey, user)
			ctx = context.WithValue(ctx, UserRoleKey, role)
			ctx = context.WithValue(ctx, SessionIDKey, session)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
func AdminOnlyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if GetUserRoleFromContext(r.Context()) != "admin" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(403)
			json.NewEncoder(w).Encode(map[string]string{"error": "Administrator access required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
func GetUserIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(UserIDKey).(string)
	return v
}
func GetUserRoleFromContext(ctx context.Context) string {
	v, _ := ctx.Value(UserRoleKey).(string)
	return v
}
