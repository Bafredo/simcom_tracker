package broker

import (
	"crypto/subtle"
	"crypto/tls"
	"fmt"
	badgerdb "github.com/dgraph-io/badger/v4"
	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/storage/badger"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
	"os"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"strings"
	"sync"
)

type Broker struct {
	server    *mqtt.Server
	closeOnce sync.Once
	closeErr  error
}
type deviceAuth struct {
	mqtt.HookBase
	cfg     *config.Config
	storage database.Storage
}

func (h *deviceAuth) ID() string { return "device-auth" }
func (h *deviceAuth) Provides(b byte) bool {
	return b == mqtt.OnConnectAuthenticate || b == mqtt.OnACLCheck
}
func (h *deviceAuth) OnConnectAuthenticate(c *mqtt.Client, p packets.Packet) bool {
	user, pass := string(p.Connect.Username), string(p.Connect.Password)
	if user == h.cfg.MQTTUsername {
		return subtle.ConstantTimeCompare([]byte(pass), []byte(h.cfg.MQTTPassword)) == 1
	}
	d, e := h.storage.GetDeviceByUUID(user)
	return e == nil && d.Secret != "" && subtle.ConstantTimeCompare([]byte(pass), []byte(d.Secret)) == 1
}
func (h *deviceAuth) OnACLCheck(c *mqtt.Client, topic string, write bool) bool {
	user := string(c.Properties.Username)
	if user == h.cfg.MQTTUsername {
		return true
	}
	if strings.ContainsAny(user, "+#/") {
		return false
	}
	d, e := h.storage.GetDeviceByUUID(user)
	if e != nil || d.Secret == "" {
		return false
	}
	if write {
		return topic == "trackers/"+user+"/telemetry" || topic == "devices/"+user+"/telemetry" || topic == "trackers/"+user+"/ack" || topic == "devices/"+user+"/ack"
	}
	return topic == "trackers/"+user+"/commands" || topic == "devices/"+user+"/command"
}
func StartBroker(cfg *config.Config, storage database.Storage) (*Broker, error) {
	server := mqtt.New(&mqtt.Options{})
	if cfg.MQTTStoragePath != "" {
		if e := os.MkdirAll(cfg.MQTTStoragePath, 0700); e != nil {
			return nil, e
		}
		options := badgerdb.DefaultOptions(cfg.MQTTStoragePath).WithSyncWrites(true)
		if e := server.AddHook(&badger.Hook{}, &badger.Options{Path: cfg.MQTTStoragePath, Options: &options}); e != nil {
			return nil, e
		}
	}
	success := false
	defer func() {
		if !success {
			_ = server.Close()
		}
	}()

	if e := server.AddHook(&deviceAuth{cfg: cfg, storage: storage}, nil); e != nil {
		return nil, e
	}
	lc := listeners.Config{ID: "tracker-tcp", Address: cfg.MQTTBindAddr}
	if cfg.MQTTTLSCert != "" {
		cert, e := tls.LoadX509KeyPair(cfg.MQTTTLSCert, cfg.MQTTTLSKey)
		if e != nil {
			return nil, e
		}
		lc.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	}
	if e := server.AddListener(listeners.NewTCP(lc)); e != nil {
		return nil, e
	}
	success = true
	go server.Serve()
	return &Broker{server: server}, nil
}
func (b *Broker) Close() error {
	if b == nil {
		return fmt.Errorf("broker not running")
	}
	b.closeOnce.Do(func() { b.closeErr = b.server.Close() })
	return b.closeErr
}
