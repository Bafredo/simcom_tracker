package mqtt

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
)

type ingestMessage struct{ message mqtt.Message }
type MQTTService struct {
	alerts          batteryNotifications
	enabledCommands bool
	inbound         chan mqtt.Message
	cancel          context.CancelFunc
	workers         sync.WaitGroup
	subscribed      atomic.Bool
	client          mqtt.Client
	storage         database.Storage
	hub             *websocket.Hub
}

func NewMQTTService(cfg *config.Config, db database.Storage, hub *websocket.Hub) *MQTTService {
	ctx, cancel := context.WithCancel(context.Background())
	s := &MQTTService{enabledCommands: cfg.EnableHardwareCommands, inbound: make(chan mqtt.Message, 128), cancel: cancel,
		storage: db,
		hub:     hub,
	}

	opts := mqtt.NewClientOptions()
	opts.AddBroker(cfg.MQTTBroker)
	opts.SetClientID("simcomtrack-gateway")
	opts.SetCleanSession(false)
	opts.SetAutoAckDisabled(true)
	opts.SetAutoReconnect(true)
	opts.SetConnectRetry(true)
	opts.SetConnectRetryInterval(3 * time.Second)
	opts.SetConnectTimeout(5 * time.Second)
	opts.SetUsername(cfg.MQTTUsername)
	opts.SetPassword(cfg.MQTTPassword)
	opts.SetTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: cfg.MQTTTLSServerName})

	opts.OnConnect = func(c mqtt.Client) {
		s.subscribed.Store(false)
		ready := true
		log.Println("MQTT client connected.")
		// Subscribe to real telemetry topics: trackers/{deviceUuid}/telemetry and devices/{deviceUuid}/telemetry
		if t := c.Subscribe("trackers/+/telemetry", 1, s.handleTelemetryMessage); !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			ready = false
			log.Print("MQTT subscription failed")
		}
		if t := c.Subscribe("devices/+/telemetry", 1, s.handleTelemetryMessage); !t.WaitTimeout(5*time.Second) || t.Error() != nil {
			ready = false
			log.Print("MQTT subscription failed")
		}
		for _, topic := range []string{"devices/+/ack", "trackers/+/ack"} {
			if t := c.Subscribe(topic, 1, s.handleTelemetryMessage); !t.WaitTimeout(5*time.Second) || t.Error() != nil {
				ready = false
			}
		}
		s.subscribed.Store(ready)
		log.Println("Subscribed to telemetry topics: trackers/+/telemetry, devices/+/telemetry")
	}

	c := mqtt.NewClient(opts)
	s.client = c
	s.workers.Add(2)
	go s.ingestWorker(ctx)
	go s.commandWorker(ctx)
	c.Connect()

	return s
}

func (s *MQTTService) handleTelemetryMessage(client mqtt.Client, msg mqtt.Message) {
	if len(msg.Payload()) > 65536 {
		msg.Ack()
		return
	}
	select {
	case s.inbound <- msg:
	default:
		log.Print("MQTT ingestion backpressure; reconnecting for redelivery")
		go client.Disconnect(0)
	}
}
func (s *MQTTService) ingestWorker(ctx context.Context) {
	defer s.workers.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-s.inbound:
			parts := strings.Split(msg.Topic(), "/")
			if len(parts) != 3 {
				msg.Ack()
				continue
			}
			var err error
			if parts[2] == "ack" {
				var ack models.CommandAck
				if json.Unmarshal(msg.Payload(), &ack) != nil || ack.DeviceID != parts[1] {
					msg.Ack()
					continue
				}
				_, err = s.ProcessAcknowledgement(&ack)
			} else {
				var payload models.TelemetryPayload
				if json.Unmarshal(msg.Payload(), &payload) != nil || payload.DeviceID != parts[1] {
					msg.Ack()
					continue
				}
				err = s.ProcessTelemetry(&payload)
			}
			if err == nil || errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrInvalid) {
				msg.Ack()
			} else {
				log.Print("MQTT persistence unavailable; message retained for redelivery")
				s.client.Disconnect(0)
			}
		}
	}
}

var ErrUnauthorized = errors.New("invalid device credentials")
var ErrInvalid = errors.New("invalid telemetry")

func (s *MQTTService) ProcessTelemetry(payload *models.TelemetryPayload) error {
	receivedAt := time.Now().UTC()
	// Look up device in database
	device, err := s.storage.GetDeviceByUUID(payload.DeviceID)
	if err != nil {
		return ErrUnauthorized
	}

	// Security: Authenticate device secret if configured
	if device.Secret == "" || subtle.ConstantTimeCompare([]byte(payload.Secret), []byte(device.Secret)) != 1 {
		return ErrUnauthorized
	}
	if math.IsNaN(payload.Latitude) || math.IsNaN(payload.Longitude) || math.IsInf(payload.Latitude, 0) || math.IsInf(payload.Longitude, 0) || payload.Latitude < -90 || payload.Latitude > 90 || payload.Longitude < -180 || payload.Longitude > 180 || payload.Battery < 0 || payload.Battery > 100 || payload.Signal < -150 || payload.Signal > 0 || payload.Speed < 0 || payload.Speed > 2000 || payload.Heading < 0 || payload.Heading >= 360 {
		return ErrInvalid
	}
	if payload.Timestamp > time.Now().Add(5*time.Minute).Unix() || payload.Timestamp != 0 && payload.Timestamp < time.Now().Add(-30*24*time.Hour).Unix() {
		return ErrInvalid
	}

	// Save real location fix to PostGIS
	ts := time.Unix(payload.Timestamp, 0)
	if payload.Timestamp == 0 {
		ts = time.Now()
	}

	loc := &models.Location{
		DeviceID:   device.ID,
		DeviceUUID: device.DeviceUUID,
		Latitude:   payload.Latitude,
		Longitude:  payload.Longitude,
		Speed:      payload.Speed,
		Heading:    payload.Heading,
		Battery:    payload.Battery,
		Signal:     payload.Signal,
		Timestamp:  ts,
	}

	hasFix := payload.HasFix == nil || *payload.HasFix
	if err := s.storage.SaveHeartbeat(loc); err != nil {
		return err
	}
	if hasFix {
		if err := s.storage.SaveLocation(loc); err != nil {
			return err
		}

	}
	// Prepare WebSocket telemetry broadcast message
	wsMsg := models.WSMessage{
		Type:      "TELEMETRY_UPDATE",
		DeviceID:  device.DeviceUUID,
		Timestamp: loc.Timestamp.Unix(),
		Data: map[string]interface{}{
			"hasFix": hasFix, "receivedAt": receivedAt,
			"id":          device.ID,
			"deviceUuid":  device.DeviceUUID,
			"name":        device.Name,
			"laptopModel": device.LaptopModel,
			"assetTag":    device.AssetTag,
			"latitude":    loc.Latitude,
			"longitude":   loc.Longitude,
			"speed":       loc.Speed,
			"heading":     loc.Heading,
			"battery":     loc.Battery,
			"signal":      loc.Signal,
			"timestamp":   loc.Timestamp,
			"status":      device.Status,
			"locked":      device.Locked,
		},
	}

	// Broadcast to all connected clients (Admin Web console & Owners)
	owner := ""
	if device.OwnerID != nil {
		owner = *device.OwnerID
	}
	s.hub.BroadcastDevice(owner, wsMsg)
	s.batteryAlert(device, payload.Battery)
	return nil
}

func (s *MQTTService) PublishCommand(deviceUUID string, cmd *models.CommandPayload) error {
	if s.client == nil || !s.client.IsConnected() {
		return fmt.Errorf("MQTT broker connection inactive")
	}

	topic1 := fmt.Sprintf("trackers/%s/commands", deviceUUID)
	topic2 := fmt.Sprintf("devices/%s/command", deviceUUID)
	data, err := json.Marshal(cmd)
	if err != nil {
		return err
	}

	token1 := s.client.Publish(topic1, 1, false, data)
	token2 := s.client.Publish(topic2, 1, false, data)
	if !token1.WaitTimeout(5*time.Second) || !token2.WaitTimeout(5*time.Second) {
		return fmt.Errorf("command publish timed out")
	}
	if token1.Error() != nil {
		return token1.Error()
	}
	return token2.Error()
}

func (s *MQTTService) Connected() bool {
	return s.client != nil && s.client.IsConnected() && s.subscribed.Load()
}
func (s *MQTTService) Close() {
	if s.cancel != nil {
		s.cancel()
	}
	if s.client != nil {
		s.client.Disconnect(250)
	}
	s.workers.Wait()
}
func (s *MQTTService) NotifyOwnership(oldOwner, newOwner string) {
	msg := models.WSMessage{Type: "OWNERSHIP_CHANGED", Timestamp: time.Now().Unix(), Data: map[string]string{"message": "Device access changed"}}
	s.hub.BroadcastToUser(oldOwner, msg)
	if newOwner != oldOwner {
		s.hub.BroadcastToUser(newOwner, msg)
	}
	s.hub.BroadcastAll(msg)
}

func (s *MQTTService) CommandsEnabled() bool { return s.enabledCommands }
func (s *MQTTService) commandWorker(ctx context.Context) {
	defer s.workers.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			commands, e := s.storage.PendingCommands()
			if e != nil {
				log.Print("Command queue unavailable")
				continue
			}
			if !s.enabledCommands || !s.Connected() {
				continue
			}
			for _, command := range commands {
				if ctx.Err() != nil {
					return
				}
				var uuid, secret string
				var ownerID *string
				var since *time.Time
				if command.DeviceSecret != "" {
					uuid = command.DeviceUUID
					secret = command.DeviceSecret
					ownerID = command.CurrentOwnerID
					since = command.CurrentOwnedSince
				} else {
					device, e := s.storage.GetDeviceByID(command.DeviceID)
					if e != nil {
						continue
					}
					var err error
					since, err = s.storage.OwnedSince(device.ID)
					if err != nil {
						continue
					}
					uuid = device.DeviceUUID
					secret = device.Secret
					ownerID = device.OwnerID
				}
				if !sameOwnership(ownerID, command.OwnerID, since, command.OwnershipStarted) {
					continue
				}
				payload := &models.CommandPayload{CommandID: command.ID, Command: "LOCK", Params: map[string]interface{}{"locked": command.DesiredLocked}, IssuedAt: time.Now().Unix(), ExpiresAt: command.ExpiresAt.Unix()}
				payload.Signature = SignCommand(uuid, secret, payload, command.DesiredLocked)
				e := s.PublishCommand(uuid, payload)
				if update := s.storage.MarkCommandSent(command.ID, e == nil); update != nil {
					log.Print("Command dispatch persistence failed")
				}
			}
		}
	}
}
func sameOwnership(a, b *string, first, second *time.Time) bool {
	owners := a == nil && b == nil || a != nil && b != nil && *a == *b
	times := first == nil && second == nil || first != nil && second != nil && first.Equal(*second)
	return owners && times
}
func SignCommand(uuid, secret string, p *models.CommandPayload, locked bool) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s\n%s\nLOCK\n%s\n%d\n%d", p.CommandID, uuid, strconv.FormatBool(locked), p.IssuedAt, p.ExpiresAt)
	return hex.EncodeToString(mac.Sum(nil))
}
func (s *MQTTService) ProcessAcknowledgement(ack *models.CommandAck) (*models.DeviceCommand, error) {
	device, e := s.storage.GetDeviceByUUID(ack.DeviceID)
	if e != nil || device.Secret == "" || subtle.ConstantTimeCompare([]byte(ack.Secret), []byte(device.Secret)) != 1 {
		return nil, ErrUnauthorized
	}
	if len(ack.CommandID) != 32 || ack.Status != "SUCCEEDED" && ack.Status != "FAILED" {
		return nil, ErrInvalid
	}
	command, e := s.storage.AcknowledgeCommand(device.ID, ack.CommandID, ack.Status, ack.Locked)
	if e != nil {
		return nil, ErrInvalid
	}
	owner := ""
	if device.OwnerID != nil {
		owner = *device.OwnerID
	}
	s.hub.BroadcastDevice(owner, models.WSMessage{Type: "COMMAND_UPDATE", DeviceID: device.DeviceUUID, Timestamp: time.Now().Unix(), Data: command})
	return command, nil
}
