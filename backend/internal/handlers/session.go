package handlers

import (
	"encoding/json"
	"net/http"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	"strings"
	"sync"
	"time"
)

func Error(w http.ResponseWriter, message string, status int) {
	var payload map[string]interface{}
	if json.Unmarshal([]byte(message), &payload) != nil {
		payload = map[string]interface{}{"error": message}
	}
	if status >= 500 {
		payload = map[string]interface{}{"error": "Service temporarily unavailable. Please try again."}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}
func (h *AuthHandler) setRefreshCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "simcomtrack_refresh", Value: value, Path: "/", HttpOnly: true, Secure: h.cfg.Production, SameSite: http.SameSiteStrictMode, MaxAge: age})
}
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	var old string
	_ = json.NewDecoder(r.Body).Decode(&req)
	browser := false
	if req.RefreshToken != "" {
		old = req.RefreshToken
	} else if cookie, e := r.Cookie("simcomtrack_refresh"); e == nil {
		browser = true
		old = cookie.Value
		if r.Header.Get("X-Simcomtrack-Client") != "web" || !h.validBrowserOrigin(r) {
			Error(w, `{"error":"Invalid refresh request"}`, 403)
			return
		}
	}
	if old == "" {
		Error(w, `{"error":"Session expired"}`, 401)
		return
	}
	next := generateSecureToken(32)
	s, e := h.storage.RotateRefresh(old, next)
	if e != nil {
		h.setRefreshCookie(w, "", -1)
		Error(w, `{"error":"Session expired"}`, 401)
		return
	}
	u, e := h.storage.GetUserByID(s.UserID)
	if e == nil && (u.Disabled || !u.IsActive || u.AuthVersion != s.AuthVersion) {
		h.setRefreshCookie(w, "", -1)
		Error(w, "Session expired", 401)
		return
	}
	if e != nil {
		Error(w, `{"error":"Session unavailable"}`, 503)
		return
	}
	token, e := h.generateJWT(u.ID, u.Role, s.ID)
	if e != nil {
		Error(w, `{"error":"Session unavailable"}`, 503)
		return
	}
	h.setRefreshCookie(w, next, 30*24*3600)
	resp := modelsAuth(token, next, s.ID, u)
	if browser {
		resp.RefreshToken = ""
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
func (h *AuthHandler) validBrowserOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	return configAllowed(origin, h.cfg.CORSAllowedOrigins)
}
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	id, _ := r.Context().Value(middleware.SessionIDKey).(string)
	if e := h.storage.RevokeSession(middleware.GetUserIDFromContext(r.Context()), id); e != nil {
		Error(w, `{"error":"Session unavailable"}`, 503)
		return
	}
	h.setRefreshCookie(w, "", -1)
	h.hub.EvictSession(id)
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}
func (h *AuthHandler) Sessions(w http.ResponseWriter, r *http.Request) {
	list, e := h.storage.ListSessions(middleware.GetUserIDFromContext(r.Context()))
	if e != nil {
		Error(w, `{"error":"Sessions unavailable"}`, 503)
		return
	}
	current, _ := r.Context().Value(middleware.SessionIDKey).(string)
	type sessionView struct {
		database.Session
		Current bool `json:"current"`
	}
	result := []sessionView{}
	for _, session := range list {
		result = append(result, sessionView{Session: session, Current: session.ID == current})
	}
	json.NewEncoder(w).Encode(result)
}
func (h *AuthHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if e := h.storage.RevokeSession(middleware.GetUserIDFromContext(r.Context()), id); e != nil {
		Error(w, `{"error":"Session not found"}`, 404)
		return
	}
	h.hub.EvictSession(id)
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}
func configAllowed(origin, allow string) bool {
	for _, v := range strings.Split(allow, ",") {
		if strings.TrimSpace(v) == origin {
			return true
		}
	}
	return false
}

func modelsAuth(token, refresh, id string, u *models.User) models.AuthResp {
	return models.AuthResp{Token: token, RefreshToken: refresh, SessionID: id, User: u}
}

type wsTicket struct {
	Token   string
	Expires time.Time
}

var tickets sync.Map

func (h *AuthHandler) WSTicket(w http.ResponseWriter, r *http.Request) {
	ticket := generateSecureToken(32)
	tickets.Store(ticket, wsTicket{Token: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), Expires: time.Now().Add(time.Minute)})
	time.AfterFunc(time.Minute, func() { tickets.Delete(ticket) })
	json.NewEncoder(w).Encode(map[string]string{"ticket": ticket})
}
func ConsumeWSTicket(id string) string {
	v, ok := tickets.LoadAndDelete(id)
	if !ok {
		return ""
	}
	t := v.(wsTicket)
	if time.Now().After(t.Expires) {
		return ""
	}
	return t.Token
}
