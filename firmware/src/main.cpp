#include <Arduino.h>
#include <ArduinoJson.h>

#include "config.h"
#include "sim7670_driver.h"
#include "flash_buffer.h"
#include "mqtt_client.h"

// ============================================================
// State machine
// ============================================================

enum TrackerState {

    STATE_INIT,
    STATE_LTE_CONNECT,
    STATE_GNSS_ACQUIRE,
    STATE_MQTT_CONNECT,
    STATE_ACTIVE_TRACKING,
    STATE_OFFLINE_BUFFERING
};

TrackerState currentState =
    STATE_INIT;

// ============================================================
// Objects
// ============================================================

SIM7670Driver modemDriver;

SimpleMQTT mqtt(
    modemDriver
);

GPSFixData currentFix;

// ============================================================
// State variables
// ============================================================

unsigned long lastTelemetryTime = 0;
unsigned long lastReconnectTime = 0;

int batteryPercent = 95;
int currentRSSI = -113;

// ============================================================
// Battery
// ============================================================

int readBatteryPercentage() {

    int raw =
        analogRead(
            BATTERY_ADC_PIN
        );

    float pinVoltage =
        (raw / 4095.0f) *
        3.3f;

    float batteryVoltage =
        pinVoltage *
        VOLTAGE_DIVIDER_RATIO;

    int percent =
        (int)(
            (
                batteryVoltage - 3.2f
            ) /
            1.0f *
            100.0f
        );

    return constrain(
        percent,
        0,
        100
    );
}

// ============================================================
// Publish event
// ============================================================

void publishEvent(
    const char* event,
    const char* status
) {

    JsonDocument doc;

    doc["deviceId"] =
        DEVICE_UUID;

    doc["event"] =
        event;

    doc["status"] =
        status;

    String payload;

    serializeJson(
        doc,
        payload
    );

    mqtt.publish(
        MQTT_TOPIC_EVENTS,
        payload
    );
}

// ============================================================
// Telemetry
// ============================================================

void sendTelemetry() {

    batteryPercent =
        readBatteryPercentage();

    currentRSSI =
        modemDriver.getRSSI();

    bool gps =
        modemDriver.readGNSS(
            currentFix
        );

    JsonDocument doc;

    doc["deviceId"] =
        DEVICE_UUID;

    doc["secret"] =
        DEVICE_SECRET;

    doc["timestamp"] =
        currentFix.utcTimestamp;

    doc["latitude"] =
        currentFix.latitude;

    doc["longitude"] =
        currentFix.longitude;

    doc["speed"] =
        currentFix.speedKmH;

    doc["heading"] =
        currentFix.heading;

    doc["altitude"] =
        currentFix.altitude;

    doc["satellites"] =
        currentFix.satellites;

    doc["battery"] =
        batteryPercent;

    doc["signal"] =
        currentRSSI;

    doc["has_fix"] =
        gps;

    String payload;

    serializeJson(
        doc,
        payload
    );

    if (
        mqtt.connected()
    ) {

        if (
            mqtt.publish(
                MQTT_TOPIC_TELEMETRY,
                payload
            )
        ) {

            Serial.print(
                "[MQTT PUB] "
            );

            Serial.println("telemetry delivered (credentials redacted)");
        }

    } else {

        Serial.println(
            "[OFFLINE] MQTT unavailable."
        );

        FlashBuffer::appendRecord(
            payload
        );

        currentState =
            STATE_OFFLINE_BUFFERING;
    }
}

// ============================================================
// Flush flash
// ============================================================

void flushOfflineBuffer() {

    if (!mqtt.connected()) {
        return;
    }

    int count =
        FlashBuffer::getPendingRecordCount();

    if (count == 0) {
        return;
    }

    Serial.printf(
        "[FS] Replaying %d records...\n",
        count
    );

    String record;

    while (
        FlashBuffer::popRecord(
            record
        )
    ) {

        if (
            !mqtt.connected()
        ) {

            FlashBuffer::appendRecord(
                record
            );

            break;
        }

        mqtt.publish(
            MQTT_TOPIC_TELEMETRY,
            record
        );

        delay(100);
    }
}

// ============================================================
// MQTT connection
// ============================================================

bool connectMQTT() {

    Serial.println(
        "[MQTT] Connecting..."
    );

    if (
        !mqtt.connect(
            MQTT_CLIENT_ID
        )
    ) {

        Serial.println(
            "[MQTT] Connection failed."
        );

        return false;
    }

    Serial.println(
        "[MQTT] CONNECT successful."
    );

    if (
        !mqtt.subscribe(
            MQTT_TOPIC_COMMANDS
        )
    ) {

        Serial.println(
            "[MQTT] Subscription failed."
        );

        mqtt.disconnect();

        return false;
    }

    Serial.println(
        "[MQTT] Command subscription successful."
    );

    return true;
}

// ============================================================
// Setup
// ============================================================

void setup() {

    Serial.begin(
        115200
    );

    delay(1500);

    Serial.println();

    Serial.println(
        "======================================================="
    );

    Serial.println(
        " SIMCOMTRACK ESP32-S3 + SIM7670G"
    );

    Serial.println(
        " MQTT END-TO-END DEMONSTRATION"
    );

    Serial.println(
        "======================================================="
    );

    // --------------------------------------------------------
    // ADC
    // --------------------------------------------------------

    analogReadResolution(
        12
    );

    // --------------------------------------------------------
    // Flash
    // --------------------------------------------------------

    if (
        !FlashBuffer::begin()
    ) {

        Serial.println(
            "[FS] WARNING: LittleFS failed."
        );
    }

    // --------------------------------------------------------
    // Modem
    // --------------------------------------------------------

    modemDriver.begin();

    modemDriver.powerCycleModem();

    currentState =
        STATE_INIT;
}

// ============================================================
// Loop
// ============================================================

void loop() {

    unsigned long now =
        millis();

    // ========================================================
    // Always process MQTT
    // ========================================================

    if (
        mqtt.connected()
    ) {

        mqtt.loop();
    }

    // ========================================================
    // State machine
    // ========================================================

    switch (
        currentState
    ) {

        // ----------------------------------------------------
        // INIT
        // ----------------------------------------------------

        case STATE_INIT:

            Serial.println(
                "[STATE] Testing modem..."
            );

            if (
                modemDriver.testAT()
            ) {

                Serial.println(
                    "[MODEM] SIM7670G responding."
                );

                currentState =
                    STATE_LTE_CONNECT;

            } else {

                Serial.println(
                    "[MODEM] No response."
                );

                modemDriver.powerCycleModem();
            }

            break;

        // ----------------------------------------------------
        // LTE
        // ----------------------------------------------------

        case STATE_LTE_CONNECT:

            Serial.println(
                "[LTE] Connecting..."
            );

            if (
                modemDriver.initLTE(
                    CELLULAR_APN
                )
            ) {

                Serial.println(
                    "[LTE] Connected."
                );

                Serial.println(
                    "[LTE] IP address:"
                );

                Serial.println(
                    modemDriver.sendATCommand(
                        "AT+CGPADDR=1",
                        3000
                    )
                );

                currentState =
                    STATE_GNSS_ACQUIRE;

            } else {

                Serial.println(
                    "[LTE] Not registered yet."
                );

                delay(3000);
            }

            break;

        // ----------------------------------------------------
        // GNSS
        // ----------------------------------------------------

        case STATE_GNSS_ACQUIRE:

            Serial.println(
                "[GNSS] Enabling..."
            );

            modemDriver.enableGNSS();

            currentState =
                STATE_MQTT_CONNECT;

            break;

        // ----------------------------------------------------
        // MQTT
        // ----------------------------------------------------

        case STATE_MQTT_CONNECT:

            if (
                connectMQTT()
            ) {

                Serial.println(
                    "[STATE] MQTT ACTIVE."
                );

                currentState =
                    STATE_ACTIVE_TRACKING;

            } else {

                Serial.println(
                    "[MQTT] Retry in 5 seconds."
                );

                delay(5000);
            }

            break;

        // ----------------------------------------------------
        // ACTIVE
        // ----------------------------------------------------

        case STATE_ACTIVE_TRACKING:

            if (
                !mqtt.connected()
            ) {

                Serial.println(
                    "[MQTT] Connection lost."
                );

                currentState =
                    STATE_OFFLINE_BUFFERING;

                break;
            }

            // Process inbound MQTT control packets & commands
            mqtt.loop();

            if (
                now -
                lastTelemetryTime >=
                TELEMETRY_INTERVAL_MS
            ) {

                lastTelemetryTime =
                    now;

                sendTelemetry();

                flushOfflineBuffer();
            }

            break;

        // ----------------------------------------------------
        // OFFLINE
        // ----------------------------------------------------

        case STATE_OFFLINE_BUFFERING:

            if (
                now -
                lastTelemetryTime >=
                TELEMETRY_INTERVAL_MS
            ) {

                lastTelemetryTime =
                    now;

                sendTelemetry();
            }

            if (
                now -
                lastReconnectTime >=
                10000
            ) {

                lastReconnectTime =
                    now;

                Serial.println(
                    "[OFFLINE] Attempting MQTT recovery..."
                );

                if (
                    modemDriver.checkNetworkRegistration()
                ) {

                    if (
                        connectMQTT()
                    ) {

                        Serial.println(
                            "[OFFLINE] MQTT restored."
                        );

                        flushOfflineBuffer();

                        currentState =
                            STATE_ACTIVE_TRACKING;
                    }
                }
            }

            break;
    }

    delay(20);
}