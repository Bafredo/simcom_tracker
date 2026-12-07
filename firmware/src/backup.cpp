// #include <Arduino.h>
// #include <ArduinoJson.h>
// #include <TinyGsmClient.h>
// #include <PubSubClient.h>
// #include "config.h"
// #include "sim7670_driver.h"
// #include "flash_buffer.h"

// // State Machine States
// enum TrackerState {
//     STATE_INIT,
//     STATE_LTE_CONNECT,
//     STATE_GNSS_ACQUIRE, 
//     STATE_MQTT_CONNECT,
//     STATE_ACTIVE_TRACKING,
//     STATE_OFFLINE_BUFFERING
// };

// TrackerState currentState = STATE_INIT;
// unsigned long lastTelemetryTime = 0;
// unsigned long lastStatusLogTime = 0;
// bool engineCutoffActive = false;

// SIM7670Driver modemDriver;

// // TinyGSM & MQTT Client Objects over Serial2
// HardwareSerial SerialAT(2);
// TinyGsm modem(SerialAT);
// TinyGsmClient client(modem);
// PubSubClient mqtt(client);

// // Cached telemetry values
// GPSFixData currentFix;
// int batteryPercent = 95;
// int currentRSSI = -70;

// int readBatteryPercentage() {
//     int rawAdc = analogRead(BATTERY_ADC_PIN);
//     float pinVoltage = (rawAdc / 4095.0f) * 3.3f;
//     float batteryVoltage = pinVoltage * VOLTAGE_DIVIDER_RATIO;
    
//     // LiPo battery voltage range: 3.2V (0%) to 4.2V (100%)
//     int percent = (int)(((batteryVoltage - 3.2f) / (4.2f - 3.2f)) * 100.0f);
//     return constrain(percent, 0, 100);
// }

// void processIncomingMQTTMessage(char* topic, byte* payload, unsigned int length) {
//     char payloadStr[length + 1];
//     memcpy(payloadStr, payload, length);
//     payloadStr[length] = '\0';

//     Serial.print("[MQTT RX] Topic: ");
//     Serial.print(topic);
//     Serial.print(" | Payload: ");
//     Serial.println(payloadStr);

//     JsonDocument doc;
//     DeserializationError err = deserializeJson(doc, payloadStr);
//     if (err) {
//         Serial.print("[MQTT] Failed to parse command JSON: ");
//         Serial.println(err.c_str());
//         return;
//     }

//     const char* cmd = doc["command"];
//     if (!cmd) return;

//     Serial.print("[CMD] Processing Remote Command: ");
//     Serial.println(cmd);

//     if (strcmp(cmd, "ENGINE_OFF") == 0) {
//         // Safety Check: Cut engine only if current speed < safety threshold (15 km/h)
//         float speed = currentFix.valid ? currentFix.speedKmH : 0.0f;
//         if (speed <= MAX_SPEED_SAFETY_CUTOFF) {
//             digitalWrite(RELAY_ENGINE_PIN, HIGH); // Trip immobilizer relay
//             engineCutoffActive = true;
//             Serial.println("[RELAY] ENGINE IMMOBILIZED (GPIO 4 HIGH)");

//             // Publish Event Notification back to server
//             JsonDocument evt;
//             evt["deviceId"] = DEVICE_UUID;
//             evt["event"] = "ENGINE_IMMOBILIZED";
//             evt["speed"] = speed;
//             evt["status"] = "SUCCESS";
//             String evtStr;
//             serializeJson(evt, evtStr);
//             mqtt.publish(MQTT_TOPIC_EVENTS, evtStr.c_str());
//         } else {
//             Serial.printf("[SAFETY INTERLOCK] Engine cutoff REJECTED! Vehicle moving at %.1f km/h\n", speed);
//             JsonDocument evt;
//             evt["deviceId"] = DEVICE_UUID;
//             evt["event"] = "ENGINE_OFF_REJECTED";
//             evt["reason"] = "SPEED_SAFETY_EXCEEDED";
//             evt["speed"] = speed;
//             String evtStr;
//             serializeJson(evt, evtStr);
//             mqtt.publish(MQTT_TOPIC_EVENTS, evtStr.c_str());
//         }
//     } else if (strcmp(cmd, "ENGINE_ON") == 0) {
//         digitalWrite(RELAY_ENGINE_PIN, LOW); // Restore engine ignition
//         engineCutoffActive = false;
//         Serial.println("[RELAY] ENGINE POWER RESTORED (GPIO 4 LOW)");

//         JsonDocument evt;
//         evt["deviceId"] = DEVICE_UUID;
//         evt["event"] = "ENGINE_RESTORED";
//         evt["status"] = "SUCCESS";
//         String evtStr;
//         serializeJson(evt, evtStr);
//         mqtt.publish(MQTT_TOPIC_EVENTS, evtStr.c_str());
//     } else if (strcmp(cmd, "FACTORY_RESET") == 0) {
//         Serial.println("[RESET] Performing Factory Reset & Buffer Wipe...");
//         FlashBuffer::clearBuffer();
//         delay(500);
//         ESP.restart();
//     }
// }

// bool connectMQTT() {
//     mqtt.setServer(MQTT_BROKER_HOST, MQTT_BROKER_PORT);
//     mqtt.setCallback(processIncomingMQTTMessage);

//     String clientID = String("ESP32_") + DEVICE_UUID;
//     Serial.printf("[MQTT] Connecting to broker %s:%d as %s...\n", MQTT_BROKER_HOST, MQTT_BROKER_PORT, clientID.c_str());

//     if (mqtt.connect(clientID.c_str())) {
//         Serial.println("[MQTT] Connected successfully!");
//         mqtt.subscribe(MQTT_TOPIC_COMMANDS);
//         Serial.printf("[MQTT] Subscribed to command topic: %s\n", MQTT_TOPIC_COMMANDS);
//         return true;
//     }

//     Serial.printf("[MQTT] Connection failed. State=%d\n", mqtt.state());
//     return false;
// }

// void flushOfflineBuffer() {
//     int pendingCount = FlashBuffer::getPendingRecordCount();
//     if (pendingCount == 0) return;

//     Serial.printf("[FS] Found %d offline records in LittleFS buffer. Replaying to MQTT...\n", pendingCount);
//     String record;
//     int replayed = 0;
//     while (FlashBuffer::popRecord(record)) {
//         if (mqtt.connected()) {
//             mqtt.publish(MQTT_TOPIC_TELEMETRY, record.c_str());
//             replayed++;
//             delay(50); // Flow control
//         } else {
//             // Put record back if connection drops mid-stream
//             FlashBuffer::appendRecord(record);
//             break;
//         }
//     }
//     Serial.printf("[FS] Replayed %d offline records successfully.\n", replayed);
// }

// void sendTelemetryFix() {
//     batteryPercent = readBatteryPercentage();
//     currentRSSI = modemDriver.getRSSI();
//     modemDriver.readGNSS(currentFix);

//     JsonDocument doc;
//     doc["deviceId"] = DEVICE_UUID;
//     doc["secret"] = DEVICE_SECRET;
//     doc["timestamp"] = currentFix.utcTimestamp;
//     doc["latitude"] = currentFix.latitude;
//     doc["longitude"] = currentFix.longitude;
//     doc["speed"] = currentFix.speedKmH;
//     doc["heading"] = currentFix.heading;
//     doc["altitude"] = currentFix.altitude;
//     doc["satellites"] = currentFix.satellites;
//     doc["battery"] = batteryPercent;
//     doc["signal"] = currentRSSI;
//     doc["engineCutoff"] = engineCutoffActive;

//     String jsonStr;
//     serializeJson(doc, jsonStr);

//     if (mqtt.connected()) {
//         mqtt.publish(MQTT_TOPIC_TELEMETRY, jsonStr.c_str());
//         Serial.print("[MQTT PUB] ");
//         Serial.println(jsonStr);
        
//         // Check and replay any historical buffer
//         flushOfflineBuffer();
//     } else {
//         Serial.println("[OFFLINE] MQTT Disconnected! Buffering payload to LittleFS flash...");
//         FlashBuffer::appendRecord(jsonStr);
//         currentState = STATE_OFFLINE_BUFFERING;
//     }
// }

// void setup() {
//     Serial.begin(115200);
//     delay(1000);
//     Serial.println("\n=======================================================");
//     Serial.println("  SIMCOMTRACK ESP32-S3 + SIM7670G Tracker Firmware");
//     Serial.println("=======================================================");

//     // Initialize Immobilizer Relay Output Pin
//     pinMode(RELAY_ENGINE_PIN, OUTPUT);
//     digitalWrite(RELAY_ENGINE_PIN, LOW); // Default: Engine ON (Normally Closed relay)

//     // Initialize Battery ADC Pin
//     analogReadResolution(12);

//     // Initialize LittleFS Offline Buffer
//     FlashBuffer::begin();

//     // Initialize Hardware SIM7670G Serial Driver
//     SerialAT.begin(115200, SERIAL_8N1, SIM7670_RX_PIN, SIM7670_TX_PIN);
//     modemDriver.begin();
//     modemDriver.powerCycleModem();
// }

// void loop() {
//     unsigned long now = millis();

//     // Process incoming MQTT packets
//     if (mqtt.connected()) {
//         mqtt.loop();
//     }

//     switch (currentState) {
//         case STATE_INIT:
//             Serial.println("[STATE] Initializing Cellular AT Modem...");
//             if (modemDriver.testAT()) {
//                 Serial.println("[STATE] SIM7670G Modem Responding OK.");
//                 currentState = STATE_LTE_CONNECT;
//             } else {
//                 Serial.println("[STATE] AT test failed. Retrying power cycle...");
//                 modemDriver.powerCycleModem();
//                 delay(2000);
//             }
//             break;

//         case STATE_LTE_CONNECT:
//     Serial.print("[LTE] Attaching to Cellular Network APN: ");
//     Serial.println(CELLULAR_APN);

//     if (modemDriver.initLTE(CELLULAR_APN)) {
//         Serial.println("[LTE] Network Registration & APN Attached!");

//         Serial.println("[DIAG] Checking PDP context...");
//         Serial.println(
//             modemDriver.sendATCommand("AT+CGATT?", 3000)
//         );

//         Serial.println("[DIAG] Checking PDP address...");
//         Serial.println(
//             modemDriver.sendATCommand("AT+CGPADDR=1", 3000)
//         );

//         Serial.println("[DIAG] Checking packet domain registration...");
//         Serial.println(
//             modemDriver.sendATCommand("AT+CGREG?", 3000)
//         );

//         Serial.println("[DIAG] Checking LTE registration...");
//         Serial.println(
//             modemDriver.sendATCommand("AT+CEREG?", 3000)
//         );

//         Serial.println("[DIAG] Checking signal...");
//         Serial.println(
//             modemDriver.sendATCommand("AT+CSQ", 3000)
//         );
//         Serial.println("[DIAG] Testing TCP connection to MQTT server...");
// Serial.println(
//     modemDriver.sendATCommand(
//         "AT+CIPOPEN=0,\"TCP\",\"20.74.242.202\",1883",
//         10000
//     )
// );
//         currentState = STATE_GNSS_ACQUIRE;

//     } else {
//         Serial.println("[LTE] Network attach pending... Retrying...");
//         delay(3000);
//     }

    
//     break;

//         case STATE_GNSS_ACQUIRE:
//             Serial.println("[GNSS] Enabling SIM7670G GNSS Engine...");
//             modemDriver.enableGNSS();
//             currentState = STATE_MQTT_CONNECT;
//             break;

//         case STATE_MQTT_CONNECT:
//             if (connectMQTT()) {
//                 currentState = STATE_ACTIVE_TRACKING;
//             } else {
//                 delay(5000);
//             }
//             break;

//         case STATE_ACTIVE_TRACKING:
//             if (!mqtt.connected()) {
//                 Serial.println("[MQTT] Connection lost. Switching to Offline Buffering...");
//                 currentState = STATE_OFFLINE_BUFFERING;
//                 break;
//             }

//             if (now - lastTelemetryTime >= TELEMETRY_INTERVAL_MS) {
//                 lastTelemetryTime = now;
//                 sendTelemetryFix();
//             }
//             break;

//         case STATE_OFFLINE_BUFFERING:
//             // Buffer fix to flash while offline
//             if (now - lastTelemetryTime >= TELEMETRY_INTERVAL_MS) {
//                 lastTelemetryTime = now;
//                 sendTelemetryFix();
//             }

//             // Attempt reconnection every 10 seconds
//             if (now - lastStatusLogTime >= 10000) {
//                 lastStatusLogTime = now;
//                 Serial.println("[OFFLINE] Attempting network & MQTT reconnection...");
//                 if (modemDriver.checkNetworkRegistration()) {
//                     if (connectMQTT()) {
//                         Serial.println("[OFFLINE] Connection restored! Flushing flash buffer...");
//                         flushOfflineBuffer();
//                         currentState = STATE_ACTIVE_TRACKING;
//                     }
//                 }
//             }
//             break;
//     }

//     delay(20);
// }
