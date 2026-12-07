// tracker-simulator exercises the real MQTT contract without operating hardware.
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"simcomtrack/backend/internal/models"
)

func main() {
	broker := flag.String("broker", "ssl://localhost:8883", "MQTT URL")
	uuid := flag.String("device", "", "Enrolled device UUID")
	ca := flag.String("ca", "", "Optional trusted CA PEM")
	insecure := flag.Bool("insecure-loopback", false, "Permit plaintext loopback development only")
	flag.Parse()
	secret := os.Getenv("TRACKER_DEVICE_SECRET")
	if *uuid == "" || len(secret) < 32 {
		log.Fatal("Provide -device and TRACKER_DEVICE_SECRET (at least 32 characters)")
	}
	u, e := url.Parse(*broker)
	if e != nil {
		log.Fatal("Invalid broker URL")
	}
	if u.Scheme != "ssl" && u.Scheme != "tls" && !(*insecure && u.Scheme == "tcp" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		log.Fatal("Verified TLS required; plaintext allowed only for explicit loopback development")
	}
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if *ca != "" {
		pem, e := os.ReadFile(*ca)
		if e != nil {
			log.Fatal(e)
		}
		pool, e := x509.SystemCertPool()
		if e != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			log.Fatal("Invalid CA PEM")
		}
		tc.RootCAs = pool
	}
	nonce := make([]byte, 8)
	if _, e = rand.Read(nonce); e != nil {
		log.Fatal(e)
	}
	opts := mqtt.NewClientOptions().AddBroker(*broker).SetTLSConfig(tc).SetClientID("simulator-" + hex.EncodeToString(nonce)).SetUsername(*uuid).SetPassword(secret).SetAutoReconnect(true).SetConnectTimeout(5 * time.Second)
	var mu sync.Mutex
	applied := map[string]models.CommandAck{}
	opts.OnConnect = func(c mqtt.Client) {
		token := c.Subscribe("devices/"+*uuid+"/command", 1, func(c mqtt.Client, m mqtt.Message) {
			if len(m.Payload()) > 16384 {
				return
			}
			var p models.CommandPayload
			if json.Unmarshal(m.Payload(), &p) != nil || p.Command != "LOCK" || len(p.CommandID) != 32 {
				return
			}
			locked, ok := p.Params["locked"].(bool)
			if !ok {
				return
			}
			signature, e := hex.DecodeString(p.Signature)
			if e != nil {
				return
			}
			mac := hmac.New(sha256.New, []byte(secret))
			fmt.Fprintf(mac, "%s\n%s\nLOCK\n%s\n%d\n%d", p.CommandID, *uuid, strconv.FormatBool(locked), p.IssuedAt, p.ExpiresAt)
			now := time.Now().Unix()
			if !hmac.Equal(signature, mac.Sum(nil)) || p.ExpiresAt <= now || p.IssuedAt > now+30 || p.ExpiresAt-p.IssuedAt > 120 {
				return
			}
			mu.Lock()
			ack, exists := applied[p.CommandID]
			if !exists {
				if len(applied) >= 1024 {
					mu.Unlock()
					return
				}
				v := locked
				ack = models.CommandAck{DeviceID: *uuid, Secret: secret, CommandID: p.CommandID, Status: "SUCCEEDED", Locked: &v}
				applied[p.CommandID] = ack
			}
			mu.Unlock()
			data, _ := json.Marshal(ack)
			c.Publish("devices/"+*uuid+"/ack", 1, false, data)
			log.Printf("SIMULATED command %s acknowledged; no hardware operated", p.CommandID)
		})
		if !token.WaitTimeout(5*time.Second) || token.Error() != nil {
			log.Print("Command subscription failed")
		}
	}
	c := mqtt.NewClient(opts)
	token := c.Connect()
	if !token.WaitTimeout(10*time.Second) || token.Error() != nil {
		log.Fatal("MQTT connection failed")
	}
	defer c.Disconnect(250)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	log.Print("SIMULATED tracker running with authenticated transport")
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			payload := map[string]interface{}{"deviceId": *uuid, "secret": secret, "has_fix": true, "latitude": -1.286389, "longitude": 36.817223, "battery": 0, "signal": -70, "timestamp": time.Now().Unix()}
			data, _ := json.Marshal(payload)
			t := c.Publish("devices/"+*uuid+"/telemetry", 1, false, data)
			if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
				log.Print("Telemetry delivery pending or failed")
			}
		}
	}
}
