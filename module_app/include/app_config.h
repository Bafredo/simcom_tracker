#ifndef APP_CONFIG_H
#define APP_CONFIG_H

// ============================================================
// SIM7670G OpenCPU Application Configuration
// ============================================================

// Device Identification (Defaults to dynamic hardware IMEI probe)
#define DEVICE_UUID_PREFIX     "SIM_"
#define DEVICE_UUID            "SIM7670G_DEFAULT"
#define USE_DYNAMIC_IMEI       1

// Cellular Network APN
#define CELLULAR_APN           "internet"
#define CELLULAR_USER          ""
#define CELLULAR_PASS          ""

// MQTT Telemetry Backend Broker
#define MQTT_BROKER_HOST       "20.74.242.202"
#define MQTT_BROKER_PORT       2354
#define MQTT_TOPIC_ACK         "trackers/ack"

// Telemetry Polling Intervals
#define TELEMETRY_INTERVAL_SEC 5
#define GNSS_POLL_INTERVAL_MS  1000

// GPIO Configuration on SIM7670G
#define PIN_RELAY_CUTOFF       12   // GPIO driving external relay / immobilizer
#define PIN_STATUS_LED         13   // System heartbeat LED

#endif // APP_CONFIG_H

#ifndef TRACKER_DEVICE_SECRET
#define TRACKER_DEVICE_SECRET ""
#endif
