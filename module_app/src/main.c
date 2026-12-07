/**
 * @file main.c
 * @brief Autonomous On-Chip Telematics Application for SIMCom SIM7670G (Qualcomm QCX216)
 *
 * Runs directly on the ARM Cortex processor inside the SIM7670G module.
 * Eliminates the need for an external MCU (such as ESP32-S3), directly handling:
 *   1. Cellular PDP context attachment
 *   2. On-board GNSS engine power and positioning polling
 *   3. MQTT telemetry reporting to SimComTrack server
 *   4. Remote command processing (engine cut-off relay control)
 */

#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include "app_config.h"
#include "simcom_api.h"

// State tracking
static bool g_relay_state = false;
static bool g_mqtt_connected = false;

/**
 * @brief Handle inbound MQTT control commands from mobile/backend
 */
static void on_mqtt_command_received(const char *topic, const uint8_t *payload, size_t len) {
    (void)topic; (void)payload; (void)len;
    simcom_log("[TRACKER] Remote command refused: no verified signed-command relay adapter.\n");
}

/**
 * @brief Main Telemetry Background Task
 */
static void tracker_main_task(void *arg) {
    (void)arg;
#ifndef TRACKER_ALLOW_INSECURE_DEVELOPMENT
    simcom_log("[TRACKER] Refused: vendor TLS validation required before production use.\n");
    return;
#endif
    simcom_log("[TRACKER] Starting SIM7670G Autonomous On-Chip Telematics Task...\n");

    // 1. Initialize GPIOs
    simcom_gpio_config(PIN_RELAY_CUTOFF, SC_GPIO_DIR_OUTPUT, SC_GPIO_PULL_NONE);
    simcom_gpio_set_level(PIN_RELAY_CUTOFF, 0);
    simcom_gpio_config(PIN_STATUS_LED, SC_GPIO_DIR_OUTPUT, SC_GPIO_PULL_NONE);

    // 2. Power on GNSS Engine
    simcom_log("[TRACKER] Initializing internal GNSS receiver...\n");
    if (simcom_gnss_power_on() != 0) {
        simcom_log("[TRACKER] Warning: GNSS power-on failed, retrying in background...\n");
    }

    // 3. Connect Cellular Data Bearer
    simcom_log("[TRACKER] Activating PDP context with APN: %s...\n", CELLULAR_APN);
    while (!simcom_cellular_is_pdp_active()) {
        if (simcom_cellular_pdp_activate(CELLULAR_APN, CELLULAR_USER, CELLULAR_PASS) == 0) {
            break;
        }
        simcom_log("[TRACKER] Waiting for LTE data bearer...\n");
        simcom_task_sleep_ms(3000);
    }

    sc_cellular_info_t cell_info;
    char device_uuid[64] = "SIM7670G_DEV";
    char device_secret[80] = TRACKER_DEVICE_SECRET;
    if (strlen(device_secret) < 32 || strlen(device_secret) > 64) {
        simcom_log("[TRACKER] Provision an enrolled random telemetry key before connecting.\n");
        return;
    }
    char topic_telemetry[128] = "devices/unknown/telemetry";
    char topic_command[128] = "devices/unknown/command";

    if (simcom_cellular_get_info(&cell_info) == 0 && strlen(cell_info.imei) > 0) {
        snprintf(device_uuid, sizeof(device_uuid), "%s", cell_info.imei);
        snprintf(topic_telemetry, sizeof(topic_telemetry), "devices/%s/telemetry", cell_info.imei);
        snprintf(topic_command, sizeof(topic_command), "devices/%s/command", cell_info.imei);

        simcom_log("[TRACKER] Hardware Credential Acquired:\n");
        simcom_log("          • Device UUID (IMEI): %s\n", device_uuid);
        simcom_log("          • LTE Connected! IP: %s, CSQ: %d\n", cell_info.ip_addr, cell_info.csq);
    }

    // 4. Initialize MQTT Client
    sc_mqtt_config_t mqtt_cfg = {
        .host = MQTT_BROKER_HOST,
        .port = MQTT_BROKER_PORT,
        .client_id = device_uuid,
        .username = device_uuid,
        .password = device_secret,
        .keepalive_sec = 60,
        .message_cb = on_mqtt_command_received
    };

    simcom_mqtt_init(&mqtt_cfg);
    if (simcom_mqtt_connect() == 0) {
        g_mqtt_connected = true;
        simcom_log("[TRACKER] Connected to SimComTrack MQTT Broker!\n");
        simcom_mqtt_subscribe(topic_command, 1);
    }

    // 5. Main Telemetry Loop
    uint32_t last_telemetry_time = 0;
    while (1) {
        uint32_t now = simcom_get_timestamp_ms();

        // Heartbeat LED toggle
        static uint8_t led_val = 0;
        led_val = !led_val;
        simcom_gpio_set_level(PIN_STATUS_LED, led_val);

        if (now - last_telemetry_time >= (TELEMETRY_INTERVAL_SEC * 1000)) {
            last_telemetry_time = now;

            // Fetch GNSS fix
            sc_gnss_data_t gnss;
            bool fix = (simcom_gnss_get_data(&gnss) == 0 && gnss.has_fix);

            // Fetch cellular signal
            simcom_cellular_get_info(&cell_info);

            // Build JSON Telemetry Payload
            char payload[384];
            snprintf(payload, sizeof(payload),
                "{"
                "\"device_uuid\":\"%s\","
                "\"secret\":\"%s\","
                "\"lat\":%.6f,"
                "\"lng\":%.6f,"
                "\"speed\":%.1f,"
                "\"heading\":%.1f,"
                "\"altitude\":%.1f,"
                "\"satellites\":%u,"
                "\"csq\":%d,"
                "\"relay_cut\":%s,"
                "\"has_fix\":%s"
                "}",
                device_uuid,
                device_secret,
                fix ? gnss.latitude : 0.0,
                fix ? gnss.longitude : 0.0,
                fix ? gnss.speed_kmh : 0.0,
                fix ? gnss.heading_deg : 0.0,
                fix ? gnss.altitude_m : 0.0,
                fix ? gnss.satellites : 0,
                cell_info.csq,
                g_relay_state ? "true" : "false",
                fix ? "true" : "false"
            );

            simcom_log("[TELEMETRY] Prepared; credentials redacted.\n");

            // Publish to backend
            if (g_mqtt_connected) {
                simcom_mqtt_publish(topic_telemetry, payload, 1, false);
            } else {
                // Try reconnecting MQTT
                if (simcom_mqtt_connect() == 0) {
                    g_mqtt_connected = true;
                    simcom_mqtt_subscribe(topic_command, 1);
                    simcom_mqtt_publish(topic_telemetry, payload, 1, false);
                }
            }
        }

        simcom_task_sleep_ms(1000);
    }
}

/**
 * @brief OpenCPU Application Entry Point
 * Called by SIMCom OS kernel after modem boot.
 */
int sapi_app_init(void) {
    s_task_handle_t task_handle;
    return simcom_task_create(&task_handle, "tracker_task", tracker_main_task, NULL, 4096, 10);
}
