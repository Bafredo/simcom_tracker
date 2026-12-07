package handlers

import (
	"context"
	cryptoRand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/email"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	mqttService "simcomtrack/backend/internal/mqtt"
)

type TrackerHandler struct {
	deliverySlots chan struct{}
	storage       database.Storage
	mqtt          *mqttService.MQTTService
	mailer        email.SystemMailer
}

func NewTrackerHandler(db database.Storage, mqtt *mqttService.MQTTService) *TrackerHandler {
	return &TrackerHandler{deliverySlots: make(chan struct{}, 8),
		storage: db,
		mqtt:    mqtt,
	}
}

func (h *TrackerHandler) SetMailer(m email.SystemMailer) {
	h.mailer = m
}

// DeviceWithLocation decorates a device with its latest GPS telemetry fix
type DeviceWithLocation = models.DeviceSnapshot

func (h *TrackerHandler) writeSnapshots(w http.ResponseWriter, r *http.Request, all bool) {
	snapshots, e := h.storage.DeviceSnapshots(middleware.GetUserIDFromContext(r.Context()), all)
	if e != nil {
		Error(w, `{"error":"Unable to load devices"}`, 503)
		return
	}
	filter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("status")))
	result := []models.DeviceSnapshot{}
	for _, item := range snapshots {
		if filter != "" && item.Status != filter {
			continue
		}
		item.LockSupported = item.LockSupported && h.mqtt != nil && h.mqtt.CommandsEnabled()
		result = append(result, item)
	}
	json.NewEncoder(w).Encode(result)
}

// =========================================================================
// 1. ADMIN INVENTORY MANAGEMENT (Device Enrollment & Assignment)
// =========================================================================

// EnrollDevice enrolls a new physical hardware laptop tracker into system inventory.
// Restricted to Administrator role.
func (h *TrackerHandler) EnrollDevice(w http.ResponseWriter, r *http.Request) {
	var req models.EnrollDeviceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusBadRequest)
		return
	}

	req.DeviceUUID = strings.TrimSpace(req.DeviceUUID)
	req.SerialNumber = strings.TrimSpace(req.SerialNumber)
	req.Name = strings.TrimSpace(req.Name)
	req.LaptopModel = strings.TrimSpace(req.LaptopModel)
	req.AssetTag = strings.TrimSpace(req.AssetTag)

	if len(req.DeviceUUID) > 64 || strings.ContainsAny(req.DeviceUUID, "+#/ \t\r\n") || len(req.Name) > 100 || len(req.SerialNumber) > 100 || len(req.AssetTag) > 100 || len(req.LaptopModel) > 100 || (req.Secret != "" && (len(req.Secret) < 32 || len(req.Secret) > 64)) {
		Error(w, `{"error":"Invalid hardware identifier, metadata, or telemetry key"}`, http.StatusBadRequest)
		return
	}
	if req.DeviceUUID == "" || req.Name == "" {
		Error(w, `{"error":"deviceUuid and name are required"}`, http.StatusBadRequest)
		return
	}

	if req.SerialNumber == "" {
		req.SerialNumber = "SN-" + req.DeviceUUID
	}
	if req.AssetTag == "" {
		req.AssetTag = req.SerialNumber
	}
	if req.Secret == "" {
		req.Secret = generateRandomSecret()
	}

	// Verify device does not already exist
	if existing, _ := h.storage.GetDeviceByUUID(req.DeviceUUID); existing != nil {
		Error(w, `{"error":"Device with UUID `+req.DeviceUUID+` already exists in inventory"}`, http.StatusConflict)
		return
	}

	// If initial user assignment requested, verify target user exists
	assignedUserID := strings.TrimSpace(req.AssignedUserID)
	if assignedUserID != "" {
		if _, err := h.storage.GetUserByID(assignedUserID); err != nil {
			Error(w, `{"error":"Assigned user not found"}`, http.StatusBadRequest)
			return
		}
	}

	code := generateSecureToken(16)
	if assignedUserID != "" {
		code = ""
	}
	dev, err := h.storage.EnrollInventory(req.DeviceUUID, req.SerialNumber, req.Name, req.LaptopModel, req.AssetTag, req.Secret, assignedUserID, code, time.Now().Add(24*time.Hour))
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(models.EnrollDeviceResp{PairingCode: code,
		Device: *dev,
		Secret: dev.Secret,
	})
}

// AdminListDevices returns the full organization asset inventory.
// Supports ?status=UNASSIGNED, ?status=ACTIVE, etc.
func (h *TrackerHandler) AdminListDevices(w http.ResponseWriter, r *http.Request) {
	h.writeSnapshots(w, r, true)
}

// AdminAssignDevice allows an Admin to directly assign an enrolled device to any employee.
func (h *TrackerHandler) AdminAssignDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) >= 4 {
			deviceID = pathParts[3]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID in URL path"}`, http.StatusBadRequest)
		return
	}

	var req models.AdminAssignDeviceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	targetUserID := strings.TrimSpace(req.UserID)
	if targetUserID == "" && req.UserEmail != "" {
		targetUser, err := h.storage.GetUserByEmail(strings.TrimSpace(req.UserEmail))
		if err != nil {
			Error(w, `{"error":"User with email `+req.UserEmail+` not found"}`, http.StatusNotFound)
			return
		}
		targetUserID = targetUser.ID
	}

	if targetUserID == "" {
		Error(w, `{"error":"userId or userEmail is required"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found in inventory"}`, http.StatusNotFound)
			return
		}
	}

	if err := h.storage.AssignDevice(dev.ID, targetUserID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	h.notify(dev)
	if h.mailer != nil {
		if newOwner, err := h.storage.GetUserByID(targetUserID); err == nil && newOwner != nil {
			sendNotification(h.deliverySlots, func(ctx context.Context) error {
				return h.mailer.SendDeviceTransferNotice(ctx, newOwner.Email, newOwner.FullName, dev.Name, dev.SerialNumber, dev.AssetTag)
			})
		}
	}
	updatedDev, _ := h.storage.GetDeviceByID(dev.ID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Device successfully assigned to employee",
		"device":  updatedDev,
	})
}

// AdminUnassignDevice removes the user binding and returns the device to UNASSIGNED inventory.
func (h *TrackerHandler) AdminUnassignDevice(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) >= 4 {
			deviceID = pathParts[3]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID in URL path"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found in inventory"}`, http.StatusNotFound)
			return
		}
	}

	if err := h.storage.DetachAuthorized(dev.ID, middleware.GetUserIDFromContext(r.Context()), middleware.GetUserRoleFromContext(r.Context())); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	h.notify(dev)
	updatedDev, _ := h.storage.GetDeviceByID(dev.ID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Device successfully unassigned and returned to inventory pool",
		"device":  updatedDev,
	})
}

// =========================================================================
// 2. USER DEVICE BINDING (Strictly Against Enrolled Inventory)
// =========================================================================

// BindTracker binds an already-enrolled inventory laptop tracker to the calling user.
// Requires: identifier (Asset Tag / Serial Number / Device UUID) and pairing secret.
func (h *TrackerHandler) BindTracker(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	role := middleware.GetUserRoleFromContext(r.Context())

	var req models.UserBindDeviceReq
	if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
		Error(w, `{"error":"Invalid pairing request"}`, 400)
		return
	}

	req.Identifier = strings.TrimSpace(req.Identifier)
	req.Secret = strings.TrimSpace(req.Secret)

	// Also support device ID in URL path: /api/v1/trackers/{id}/bind
	pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	var dev *models.Device
	var err error

	if len(pathParts) >= 4 && pathParts[3] != "bind" {
		dev, err = h.storage.GetDeviceByID(pathParts[3])
	} else if req.Identifier != "" {
		dev, err = h.storage.GetDeviceByIdentifier(req.Identifier)
	}

	if err != nil || dev == nil {
		Error(w, `{"error":"Device not found in enrolled inventory. Please request your IT administrator to enroll this asset first."}`, http.StatusNotFound)
		return
	}

	if role != "admin" {
		if req.Secret == "" || h.storage.ClaimPairing(dev.ID, req.Secret, userID) != nil {
			Error(w, `{"error":"Invalid, expired, or already used pairing code"}`, 409)
			return
		}
	} else {
		if e := h.storage.BindDevice(dev.ID, userID); e != nil {
			Error(w, `{"error":"Device is already assigned"}`, 409)
			return
		}
	}
	h.notify(dev)
	updatedDev, _ := h.storage.GetDeviceByID(dev.ID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Laptop tracker successfully bound to your account!",
		"device":  updatedDev,
	})
}

// UnbindTracker unbinds a laptop tracker from the user and returns it to UNASSIGNED inventory.
func (h *TrackerHandler) UnbindTracker(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	role := middleware.GetUserRoleFromContext(r.Context())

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

	// Verify user is owner or admin
	if role != "admin" && (dev.OwnerID == nil || *dev.OwnerID != userID) {
		Error(w, `{"error":"Forbidden: you do not own this device"}`, http.StatusForbidden)
		return
	}

	if err := h.storage.DetachAuthorized(dev.ID, middleware.GetUserIDFromContext(r.Context()), middleware.GetUserRoleFromContext(r.Context())); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	h.notify(dev)
	updatedDev, _ := h.storage.GetDeviceByID(dev.ID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Laptop successfully unbound and returned to unassigned inventory",
		"device":  updatedDev,
	})
}

// ListTrackers returns laptop trackers.
// Regular employees view only their assigned laptops.
// Admins view the full inventory.
func (h *TrackerHandler) ListTrackers(w http.ResponseWriter, r *http.Request) {
	all := middleware.GetUserRoleFromContext(r.Context()) == "admin" && r.URL.Query().Get("all") != "false" && r.URL.Query().Get("all") != "0"
	h.writeSnapshots(w, r, all)
}

// RegisterTracker intercepts direct creation.
// If caller is Admin -> delegates to EnrollDevice.
// If caller is regular User -> rejects with instructional 403 Forbidden.
func (h *TrackerHandler) RegisterTracker(w http.ResponseWriter, r *http.Request) {
	role := middleware.GetUserRoleFromContext(r.Context())
	if role != "admin" {
		Error(w, `{"error":"Forbidden: Regular users cannot enroll new hardware trackers into the system. Please use /api/v1/trackers/bind to bind an enrolled inventory device."}`, http.StatusForbidden)
		return
	}
	h.EnrollDevice(w, r)
}

// UpdateTracker modifies laptop tracker metadata (name, model, asset tag, status)
func (h *TrackerHandler) UpdateTracker(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	role := middleware.GetUserRoleFromContext(r.Context())

	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) > 0 {
			deviceID = pathParts[len(pathParts)-1]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		// Also allow lookup by device UUID
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found"}`, http.StatusNotFound)
			return
		}
	}

	if role != "admin" && (dev.OwnerID == nil || *dev.OwnerID != userID) {
		Error(w, `{"error":"Forbidden: you cannot modify this device"}`, http.StatusForbidden)
		return
	}

	var req models.UpdateTrackerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	validation := database.AdminDeviceUpdate{Name: req.Name, LaptopModel: req.LaptopModel, AssetTag: req.AssetTag, Status: req.Status}
	if e := validation.Validate(); e != nil {
		Error(w, e.Error(), 422)
		return
	}
	req.Status = validation.Status
	if req.Status == "UNASSIGNED" && dev.OwnerID != nil {
		Error(w, `{"error":"Remove ownership before marking unassigned"}`, 409)
		return
	}
	updated, err := h.storage.UpdateAuthorized(dev.ID, userID, role, req.Name, req.LaptopModel, req.AssetTag, req.Status)
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updated)
}

// DeleteTracker decommissions/removes a laptop tracker (Admin only)
func (h *TrackerHandler) DeleteTracker(w http.ResponseWriter, r *http.Request) {
	role := middleware.GetUserRoleFromContext(r.Context())
	if role != "admin" {
		Error(w, `{"error":"Forbidden: Administrator privilege required to decommission devices"}`, http.StatusForbidden)
		return
	}

	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) > 0 {
			deviceID = pathParts[len(pathParts)-1]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	if err := h.storage.DeleteDevice(deviceID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Tracker successfully deleted from system inventory",
	})
}

// GenerateTransferToken creates a 15-minute transfer token (e.g. 5AB9-KD82)
func (h *TrackerHandler) GenerateTransferToken(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	role := middleware.GetUserRoleFromContext(r.Context())

	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) >= 4 {
			deviceID = pathParts[3]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found"}`, http.StatusNotFound)
			return
		}
	}

	if role != "admin" && (dev.OwnerID == nil || *dev.OwnerID != userID) {
		Error(w, `{"error":"Forbidden: you do not own this device"}`, http.StatusForbidden)
		return
	}

	if dev.OwnerID == nil {
		Error(w, `{"error":"Only an assigned device can be transferred"}`, 409)
		return
	}
	tokenCode := generateSecureToken(16)
	transfer, err := h.storage.CreateTransfer(dev.ID, *dev.OwnerID, tokenCode, 15)
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	transfer.Token = tokenCode
	json.NewEncoder(w).Encode(transfer)
}

// ClaimDevice accepts a transfer token and changes ownership
func (h *TrackerHandler) ClaimDevice(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	var req struct {
		Token string `json:"token"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		Error(w, `{"error":"Invalid request payload"}`, http.StatusBadRequest)
		return
	}

	tr, err := h.storage.GetTransferByToken(strings.ToLower(strings.TrimSpace(req.Token)))
	if err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusBadRequest)
		return
	}

	oldDev, _ := h.storage.GetDeviceByID(tr.DeviceID)
	if err := h.storage.CompleteTransfer(tr.ID, userID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	if oldDev != nil {
		h.notify(oldDev)
		if h.mailer != nil {
			if newOwner, err := h.storage.GetUserByID(userID); err == nil && newOwner != nil {
				sendNotification(h.deliverySlots, func(ctx context.Context) error {
					return h.mailer.SendDeviceTransferNotice(ctx, newOwner.Email, newOwner.FullName, oldDev.Name, oldDev.SerialNumber, oldDev.AssetTag)
				})
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Device transferred to your account",
		"status":  "COMPLETED",
	})
}

// FactoryRelease marks device as UNASSIGNED so anyone can pair
func (h *TrackerHandler) FactoryRelease(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserIDFromContext(r.Context())
	role := middleware.GetUserRoleFromContext(r.Context())

	deviceID := r.PathValue("id")
	if deviceID == "" {
		pathParts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(pathParts) >= 4 {
			deviceID = pathParts[3]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found"}`, http.StatusNotFound)
			return
		}
	}

	if role != "admin" && (dev.OwnerID == nil || *dev.OwnerID != userID) {
		Error(w, `{"error":"Forbidden: you do not own this device"}`, http.StatusForbidden)
		return
	}

	if err := h.storage.DetachAuthorized(dev.ID, userID, role); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	h.notify(dev)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Device removed from your account. Hardware credentials are unchanged.",
	})
}

func generateRandomSecret() string {
	b := make([]byte, 32)
	if _, e := cryptoRand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

func (h *TrackerHandler) notify(old *models.Device) {
	if h.mqtt == nil {
		return
	}
	oldOwner := ""
	if old.OwnerID != nil {
		oldOwner = *old.OwnerID
	}
	nextOwner := ""
	if d, e := h.storage.GetDeviceByID(old.ID); e == nil && d.OwnerID != nil {
		nextOwner = *d.OwnerID
	}
	h.mqtt.NotifyOwnership(oldOwner, nextOwner)
}
func (h *TrackerHandler) IssuePairing(w http.ResponseWriter, r *http.Request) {
	code := generateSecureToken(16)
	if e := h.storage.IssuePairing(r.PathValue("id"), code, time.Now().Add(24*time.Hour)); e != nil {
		Error(w, `{"error":"Pairing requires an unassigned device"}`, 409)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"pairingCode": code, "expiresAt": time.Now().Add(24 * time.Hour).Format(time.RFC3339)})
}
func (h *TrackerHandler) CancelTransfer(w http.ResponseWriter, r *http.Request) {
	d, e := h.storage.GetDeviceByID(r.PathValue("id"))
	if e != nil {
		Error(w, `{"error":"Device not found"}`, 404)
		return
	}
	user := middleware.GetUserIDFromContext(r.Context())
	if middleware.GetUserRoleFromContext(r.Context()) != "admin" && (d.OwnerID == nil || *d.OwnerID != user) {
		Error(w, `{"error":"Forbidden"}`, 403)
		return
	}
	if e = h.storage.CancelTransferAuthorized(d.ID, user, middleware.GetUserRoleFromContext(r.Context())); e != nil {
		Error(w, `{"error":"Unable to cancel transfer"}`, 503)
		return
	}
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// AdminUpdateTracker gives the administrator full power to modify any attribute of a device
func (h *TrackerHandler) AdminUpdateTracker(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) > 0 {
			deviceID = parts[len(parts)-1]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found in inventory"}`, http.StatusNotFound)
			return
		}
	}

	var req database.AdminDeviceUpdate
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&req); e != nil {
		Error(w, `{"error":"Invalid device edit. Hardware commands must use the command action."}`, 400)
		return
	}
	if e := req.Validate(); e != nil {
		Error(w, e.Error(), 422)
		return
	}
	updated, e := h.storage.UpdateAdminDevice(dev.ID, req)
	if e != nil {
		Error(w, `{"error":"Device update failed. Check the selected owner and try again."}`, 409)
		return
	}
	h.notify(dev)
	json.NewEncoder(w).Encode(updated)
}

// AdminSetLock allows an administrator to remotely lock or unlock any device
func (h *TrackerHandler) AdminSetLock(w http.ResponseWriter, r *http.Request) { h.RequestLock(w, r) }

// AdminPurgeHistory wipes location telemetry for a decommissioned or sensitive device
func (h *TrackerHandler) AdminPurgeHistory(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if deviceID == "" {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 5 {
			deviceID = parts[4]
		}
	}
	if deviceID == "" {
		Error(w, `{"error":"Missing device ID"}`, http.StatusBadRequest)
		return
	}

	dev, err := h.storage.GetDeviceByID(deviceID)
	if err != nil {
		dev, err = h.storage.GetDeviceByUUID(deviceID)
		if err != nil {
			Error(w, `{"error":"Device not found"}`, http.StatusNotFound)
			return
		}
	}

	if err := h.storage.DeleteDeviceLocations(dev.ID); err != nil {
		Error(w, `{"error":"Unable to complete the request. Check the details and try again."}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Device location history successfully purged",
	})
}
