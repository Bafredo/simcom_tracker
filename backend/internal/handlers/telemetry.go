package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/email"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	mqttService "simcomtrack/backend/internal/mqtt"
)

type TelemetryHandler struct {
	storage database.Storage
	mqtt    *mqttService.MQTTService
}

func NewTelemetryHandler(db database.Storage, mqtt *mqttService.MQTTService) *TelemetryHandler {
	return &TelemetryHandler{
		storage: db,
		mqtt:    mqtt,
	}
}

func (h *TelemetryHandler) SetMailer(m email.SystemMailer) {
	if h.mqtt != nil {
		h.mqtt.SetMailer(m)
	}
}

func (h *TelemetryHandler) IngestHTTP(w http.ResponseWriter, r *http.Request) {
	var payload models.TelemetryPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		Error(w, `{"error":"Invalid telemetry JSON"}`, http.StatusBadRequest)
		return
	}

	if payload.DeviceID == "" {
		Error(w, `{"error":"deviceId is required"}`, http.StatusBadRequest)
		return
	}

	// Security: Device verification and secret validation
	device, err := h.storage.GetDeviceByUUID(payload.DeviceID)
	if err != nil {
		Error(w, `{"error":"Unknown or unregistered device"}`, http.StatusNotFound)
		return
	}

	if device.Secret != "" && payload.Secret != device.Secret {
		Error(w, `{"error":"Unauthorized: invalid device secret"}`, http.StatusUnauthorized)
		return
	}

	if err := h.mqtt.ProcessTelemetry(&payload); err != nil {
		status := 503
		if errors.Is(err, mqttService.ErrInvalid) {
			status = 422
		}
		if errors.Is(err, mqttService.ErrUnauthorized) {
			status = 401
		}
		Error(w, `{"error":"Telemetry rejected"}`, status)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "ACCEPTED",
	})
}

func (h *TelemetryHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(pathParts) < 4 {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}
	deviceID := pathParts[3]

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		Error(w, `{"error":"Device not found"}`, http.StatusNotFound)
		return
	}

	role := middleware.GetUserRoleFromContext(r.Context())
	if role != "admin" && (dev.OwnerID == nil || *dev.OwnerID != userID) {
		Error(w, `{"error":"Forbidden: you do not own this device"}`, http.StatusForbidden)
		return
	}

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	var from, to time.Time
	if fromStr != "" {
		var e error
		from, e = time.Parse(time.RFC3339, fromStr)
		if e != nil {
			Error(w, `{"error":"Invalid from date"}`, 400)
			return
		}
	} else {
		from = time.Now().Add(-24 * time.Hour) // Default last 24 hours
	}
	if toStr != "" {
		var e error
		to, e = time.Parse(time.RFC3339, toStr)
		if e != nil {
			Error(w, `{"error":"Invalid to date"}`, 400)
			return
		}
	} else {
		to = time.Now().Add(5 * time.Minute)
	}

	if !from.Before(to) || to.Sub(from) > 31*24*time.Hour {
		Error(w, `{"error":"History range must be ordered and no longer than 31 days"}`, 422)
		return
	}
	var ownershipStart *time.Time
	if role != "admin" {
		since, e := h.storage.OwnedSince(dev.ID)
		if e != nil || since == nil {
			Error(w, `{"error":"History unavailable"}`, 503)
			return
		}
		ownershipStart = since
		if from.Before(*since) {
			from = *since
		}
	}
	limit := 1000
	if text := r.URL.Query().Get("limit"); text != "" {
		n, e := strconv.Atoi(text)
		if e != nil || n < 1 || n > 1000 {
			Error(w, `{"error":"limit must be between 1 and 1000"}`, 422)
			return
		}
		limit = n
	}
	var cursor struct {
		Timestamp time.Time `json:"timestamp"`
		ID        int64     `json:"id"`
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		data, e := base64.RawURLEncoding.DecodeString(raw)
		if len(raw) > 256 || e != nil || json.Unmarshal(data, &cursor) != nil || cursor.Timestamp.IsZero() || cursor.ID < 1 {
			Error(w, `{"error":"Invalid history cursor"}`, 422)
			return
		}
	}
	locs, err := h.storage.HistoryPage(dev.ID, from, to, cursor.Timestamp, cursor.ID, limit+1, ownershipStart)
	if err != nil {
		Error(w, `{"error":"Failed to query location history"}`, http.StatusInternalServerError)
		return
	}

	if ownershipStart != nil {
		current, e := h.storage.GetDeviceByID(dev.ID)
		since, se := h.storage.OwnedSince(dev.ID)
		if e != nil || se != nil || current.OwnerID == nil || *current.OwnerID != userID || since == nil || !since.Equal(*ownershipStart) {
			Error(w, `{"error":"Device ownership changed; reload your devices"}`, 403)
			return
		}
		filtered := []models.Location{}
		for _, loc := range locs {
			if !loc.CreatedAt.Before(*ownershipStart) {
				filtered = append(filtered, loc)
			}
		}
		locs = filtered
	}
	truncated := len(locs) > limit
	nextCursor := ""
	if truncated {
		locs = locs[:limit]
		last := locs[len(locs)-1]
		cursor.Timestamp = last.Timestamp
		cursor.ID = last.ID
		raw, _ := json.Marshal(cursor)
		nextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	if locs == nil {
		locs = []models.Location{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"truncated": truncated, "nextCursor": nextCursor,
		"deviceId":   dev.ID,
		"deviceUuid": dev.DeviceUUID,
		"deviceName": dev.Name,
		"count":      len(locs),
		"history":    locs,
	})
}
