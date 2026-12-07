package broker

import (
	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/packets"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"testing"
)

func TestDeviceCredentialsAndTopicIsolation(t *testing.T) {
	db := database.NewMemoryStorage()
	_, err := db.CreateDevice("device-a", "serial-a", "A", "", "", "random-device-secret", "")
	if err != nil {
		t.Fatal(err)
	}
	hook := deviceAuth{cfg: &config.Config{MQTTUsername: "gateway", MQTTPassword: "private-service-password"}, storage: db}
	client := &mqtt.Client{Properties: mqtt.ClientProperties{Username: []byte("device-a")}}
	for _, test := range []struct {
		user, password string
		allowed        bool
	}{{"device-a", "", false}, {"device-a", "wrong", false}, {"device-a", "random-device-secret", true}, {"gateway", "private-service-password", true}, {"unknown", "random-device-secret", false}} {
		packet := packets.Packet{}
		packet.Connect.Username = []byte(test.user)
		packet.Connect.Password = []byte(test.password)
		if got := hook.OnConnectAuthenticate(client, packet); got != test.allowed {
			t.Fatalf("authenticate %s: %v", test.user, got)
		}
	}
	for _, test := range []struct {
		topic          string
		write, allowed bool
	}{{"devices/device-a/telemetry", true, true}, {"trackers/device-a/commands", false, true}, {"devices/device-b/telemetry", true, false}, {"devices/device-b/command", false, false}, {"devices/+/command", false, false}, {"devices/device-a/command", true, false}, {"devices/device-a/telemetry", false, false}} {
		if got := hook.OnACLCheck(client, test.topic, test.write); got != test.allowed {
			t.Fatalf("ACL %s: %v", test.topic, got)
		}
	}
}
