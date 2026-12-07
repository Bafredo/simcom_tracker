package mqtt

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	paho "github.com/eclipse/paho.mqtt.golang"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"simcomtrack/backend/internal/broker"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/models"
	"simcomtrack/backend/internal/websocket"
	"testing"
	"time"
)

func waitFor(t *testing.T, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("Timed out waiting for integration state")
}
func freeAddress(t *testing.T) string {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	a := l.Addr().String()
	l.Close()
	return a
}
func TestBrokerTelemetryAndAcknowledgedCommand(t *testing.T) {
	db := database.NewMemoryStorage()
	u, e := db.CreateUser("mqtt@test.invalid", "hash", "Owner", "user")
	if e != nil {
		t.Fatal(e)
	}
	d, e := db.CreateDevice("integration-device", "integration-serial", "Tracker", "", "", "integration-secret-at-least-32-characters", u.ID)
	if e != nil {
		t.Fatal(e)
	}
	addr := freeAddress(t)
	cfg := &config.Config{MQTTStoragePath: filepath.Join(t.TempDir(), "broker"), MQTTBindAddr: addr, MQTTBroker: "tcp://" + addr, MQTTUsername: "gateway", MQTTPassword: "integration-service-secret-32-characters", EnableHardwareCommands: true}
	b, e := broker.StartBroker(cfg, db)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	s := NewMQTTService(cfg, db, websocket.NewHub())
	defer s.Close()
	waitFor(t, s.Connected)
	opts := paho.NewClientOptions().AddBroker(cfg.MQTTBroker).SetClientID("integration-tracker").SetUsername(d.DeviceUUID).SetPassword(d.Secret).SetAutoReconnect(true).SetMaxReconnectInterval(time.Second)
	c := paho.NewClient(opts)
	token := c.Connect()
	if !token.WaitTimeout(3*time.Second) || token.Error() != nil {
		t.Fatal("device connection failed")
	}
	defer c.Disconnect(100)
	token = c.Subscribe("devices/"+d.DeviceUUID+"/command", 1, func(c paho.Client, m paho.Message) {
		var p models.CommandPayload
		if json.Unmarshal(m.Payload(), &p) != nil {
			return
		}
		locked, ok := p.Params["locked"].(bool)
		if !ok || p.Signature != SignCommand(d.DeviceUUID, d.Secret, &p, locked) {
			return
		}
		data, _ := json.Marshal(models.CommandAck{DeviceID: d.DeviceUUID, Secret: d.Secret, CommandID: p.CommandID, Status: "SUCCEEDED", Locked: &locked})
		c.Publish("devices/"+d.DeviceUUID+"/ack", 1, false, data)
	})
	if !token.WaitTimeout(3*time.Second) || token.Error() != nil {
		t.Fatal("subscribe failed")
	}
	payload := fmt.Sprintf(`{"deviceId":%q,"secret":%q,"latitude":0,"longitude":36,"battery":0,"signal":-70,"has_fix":true}`, d.DeviceUUID, d.Secret)
	token = c.Publish("devices/"+d.DeviceUUID+"/telemetry", 1, false, payload)
	token.WaitTimeout(3 * time.Second)
	waitFor(t, func() bool {
		l, e := db.GetLatestLocation(d.ID)
		return e == nil && l.Battery == 0 && l.Longitude == 36
	})
	if e = db.SetLockCapability(d.ID, true); e != nil {
		t.Fatal(e)
	}
	if _, e = db.QueueLock(d.ID, u.ID, "user", "0123456789abcdef0123456789abcdef", true); e != nil {
		t.Fatal(e)
	}
	waitFor(t, func() bool { device, e := db.GetDeviceByID(d.ID); return e == nil && device.Locked })
	// Restart the broker, then verify that gateway and device reconnect and resubscribe.
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	s.subscribed.Store(false)
	restarted, e := broker.StartBroker(cfg, db)
	if e != nil {
		t.Fatal(e)
	}
	defer restarted.Close()
	waitFor(t, s.Connected)
	waitFor(t, c.IsConnected)
	payload = fmt.Sprintf(`{"deviceId":%q,"secret":%q,"latitude":1,"longitude":37,"battery":0,"signal":-70,"has_fix":true}`, d.DeviceUUID, d.Secret)
	token = c.Publish("devices/"+d.DeviceUUID+"/telemetry", 1, false, payload)
	token.WaitTimeout(3 * time.Second)
	waitFor(t, func() bool { l, e := db.GetLatestLocation(d.ID); return e == nil && l.Longitude == 37 })

}
func TestBrokerTLSRejectsUnknownCAAndWrongHostname(t *testing.T) {
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	priv := filepath.Join(dir, "key.pem")
	if e = os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600); e != nil {
		t.Fatal(e)
	}
	addr := freeAddress(t)
	b, e := broker.StartBroker(&config.Config{MQTTBindAddr: addr, MQTTUsername: "gateway", MQTTPassword: "service-secret", MQTTTLSCert: cert, MQTTTLSKey: priv}, database.NewMemoryStorage())
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	roots := x509.NewCertPool()
	parsed, _ := x509.ParseCertificate(der)
	roots.AddCert(parsed)
	for _, tc := range []struct {
		name  string
		roots *x509.CertPool
		host  string
		ok    bool
	}{{"trusted", roots, "localhost", true}, {"unknown CA", x509.NewCertPool(), "localhost", false}, {"wrong hostname", roots, "wrong.invalid", false}} {
		t.Run(tc.name, func(t *testing.T) {
			conn, e := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", addr, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: tc.roots, ServerName: tc.host})
			if conn != nil {
				conn.Close()
			}
			if (e == nil) != tc.ok {
				t.Fatalf("TLS accepted=%v, want %v", e == nil, tc.ok)
			}
		})
	}
}
