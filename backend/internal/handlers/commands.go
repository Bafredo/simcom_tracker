package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	mqttService "simcomtrack/backend/internal/mqtt"
)

func (h *TrackerHandler) commandDevice(w http.ResponseWriter, r *http.Request) (*models.Device, bool) {
	d, e := h.storage.GetDeviceByID(r.PathValue("id"))
	if e != nil {
		Error(w, `{"error":"Device not found"}`, 404)
		return nil, false
	}
	if middleware.GetUserRoleFromContext(r.Context()) != "admin" && (d.OwnerID == nil || *d.OwnerID != middleware.GetUserIDFromContext(r.Context())) {
		Error(w, `{"error":"Device access denied"}`, 403)
		return nil, false
	}
	return d, true
}
func (h *TrackerHandler) RequestLock(w http.ResponseWriter, r *http.Request) {
	d, ok := h.commandDevice(w, r)
	if !ok {
		return
	}
	if h.mqtt == nil || !h.mqtt.CommandsEnabled() {
		Error(w, `{"error":"Remote controls are unavailable until hardware has been verified."}`, 409)
		return
	}
	var req struct {
		Locked *bool `json:"locked"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || req.Locked == nil {
		Error(w, `{"error":"A boolean locked value is required"}`, 422)
		return
	}
	c, e := h.storage.QueueLock(d.ID, middleware.GetUserIDFromContext(r.Context()), middleware.GetUserRoleFromContext(r.Context()), generateSecureToken(16), *req.Locked)
	if e != nil {
		status := 409
		if errors.Is(e, database.ErrForbidden) {
			status = 403
		}
		Error(w, "Unable to queue this command. Check device access, capability and pending requests.", status)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if h.mailer != nil && d.OwnerID != nil {
		action := "REMOTE LOCK / IMMOBILIZE"
		if !*req.Locked {
			action = "REMOTE UNLOCK"
		}
		actorID := middleware.GetUserIDFromContext(r.Context())
		actorName := "Administrator"
		if u, err := h.storage.GetUserByID(actorID); err == nil && u != nil {
			actorName = u.FullName
		}
		if owner, err := h.storage.GetUserByID(*d.OwnerID); err == nil && owner != nil {
			go func() {
				_ = h.mailer.SendDeviceSecurityAlert(context.Background(), owner.Email, owner.FullName, d.Name, d.SerialNumber, action, actorName)
			}()
		}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"command": c, "message": "Request queued. Waiting for confirmation from the device."})
}
func (h *TrackerHandler) Commands(w http.ResponseWriter, r *http.Request) {
	d, ok := h.commandDevice(w, r)
	if !ok {
		return
	}
	supported, e := h.storage.LockCapability(d.ID)
	if e != nil {
		Error(w, `{"error":"Unable to read capabilities"}`, 503)
		return
	}
	list, e := h.storage.ListDeviceCommands(d.ID)
	if e != nil {
		Error(w, `{"error":"Unable to read commands"}`, 503)
		return
	}
	if middleware.GetUserRoleFromContext(r.Context()) != "admin" {
		since, e := h.storage.OwnedSince(d.ID)
		if e != nil || since == nil {
			Error(w, `{"error":"Device access changed"}`, 403)
			return
		}
		filtered := []models.DeviceCommand{}
		for _, c := range list {
			if !c.CreatedAt.Before(*since) {
				filtered = append(filtered, c)
			}
		}
		list = filtered
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"lockSupported": supported && h.mqtt != nil && h.mqtt.CommandsEnabled(), "confirmedLocked": d.Locked, "commands": list})
}
func (h *TrackerHandler) SetCapabilities(w http.ResponseWriter, r *http.Request) {
	d, ok := h.commandDevice(w, r)
	if !ok {
		return
	}
	var req struct {
		LockSupported *bool `json:"lockSupported"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil || req.LockSupported == nil {
		Error(w, `{"error":"lockSupported must be a boolean"}`, 422)
		return
	}
	if e := h.storage.SetLockCapability(d.ID, *req.LockSupported); e != nil {
		Error(w, `{"error":"Unable to update capabilities"}`, 503)
		return
	}
	json.NewEncoder(w).Encode(map[string]bool{"lockSupported": *req.LockSupported})
}
func (h *TelemetryHandler) Acknowledge(w http.ResponseWriter, r *http.Request) {
	var ack models.CommandAck
	if json.NewDecoder(r.Body).Decode(&ack) != nil {
		Error(w, `{"error":"Invalid acknowledgement"}`, 422)
		return
	}
	c, e := h.mqtt.ProcessAcknowledgement(&ack)
	if e != nil {
		status := 409
		if errors.Is(e, mqttService.ErrUnauthorized) {
			status = 401
		}
		Error(w, `{"error":"Acknowledgement rejected"}`, status)
		return
	}
	json.NewEncoder(w).Encode(c)
}
