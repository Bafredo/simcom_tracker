#ifndef CONFIG_H
#define CONFIG_H

// ============================================================
// SIM7670G UART Pinout on ESP32-S3
// ============================================================

#define SIM7670_TX_PIN         17
#define SIM7670_RX_PIN         18
#define SIM7670_PWR_PIN        16
#define SIM7670_FLT_PIN        15

// ============================================================
// Laptop Tracker Battery ADC Sensing
// ============================================================

#define BATTERY_ADC_PIN        1
#define VOLTAGE_DIVIDER_RATIO  2.0f

// ============================================================
// Cellular Network APN
// ============================================================

#define CELLULAR_APN           "internet"
#define CELLULAR_USER          ""
#define CELLULAR_PASS          ""

// ============================================================
// Laptop Tracker Device Identity
// ============================================================

#define DEVICE_UUID            "FRD-1001"
#ifndef DEVICE_SECRET
#define DEVICE_SECRET "" // Provision the random telemetry key returned by enrollment.
#endif

// ============================================================
// Telemetry Interval (ms)
// ============================================================

#define TELEMETRY_INTERVAL_MS  5000

// ============================================================
// MQTT Gateway Server Credentials
// ============================================================

#define MQTT_BROKER_HOST       "20.74.242.202"
#define MQTT_BROKER_PORT       2354

#define MQTT_CLIENT_ID         "ESP32_FRD-1001"

#define MQTT_TOPIC_TELEMETRY "trackers/" DEVICE_UUID "/telemetry"
#define MQTT_TOPIC_COMMANDS "trackers/" DEVICE_UUID "/commands"
#define MQTT_TOPIC_EVENTS     "trackers/FRD-1001/events"

// ============================================================
// LittleFS Offline Flash Buffer
// ============================================================

#define OFFLINE_BUFFER_PATH    "/offline_buffer.jsonl"
#define MAX_OFFLINE_RECORDS    1000

#endif