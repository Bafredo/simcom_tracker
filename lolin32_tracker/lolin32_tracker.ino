/**
 * @file lolin32_tracker.ino
 * @brief Standalone SIM7670G LTE/GNSS MQTT Tracker for Wemos LOLIN32 Lite (ESP32)
 *
 * Uses the exact same binary MQTT 3.1.1 over AT+CIPOPEN/AT+CIPSEND protocol
 * and dual GNSS parser as `arduino_tracker/arduino_tracker.ino`, tailored for
 * the Wemos LOLIN32 Lite (3.3V GPIO logic, Serial2 on GPIO 16/17, free USB Serial).
 *
 * Wemos LOLIN32 Lite Wiring (3.3V Native — No Voltage Divider Needed):
 *   LOLIN32 Lite GPIO 16 (RX2) <--- SIM7670G TXD
 *   LOLIN32 Lite GPIO 17 (TX2) ---> SIM7670G RXD
 *   LOLIN32 Lite GPIO 4        ---> SIM7670G PWRKEY (optional boot pulse)
 *   LOLIN32 Lite GND           <--> SIM7670G GND <--> 5V/2-3A PSU GND
 *   External 5V/2-3A PSU +5V   ---> SIM7670G 5V/VCC (LOLIN32 Lite has no 5V pin)
 *   LOLIN32 Lite GPIO 22       ---> Built-in Status LED (active LOW)
 */

#include <Arduino.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

// ============================================================
// 1. User Configuration (Edit Before Flashing)
// ============================================================

// Cellular APN for your SIM card (e.g., "safaricom", "internet", "airtelgprs")
#define CELLULAR_APN          "internet"

// Transport selection:
//   1 = HTTPS POST to /api/v1/telemetry/ingest via SIM7670G TLS/HTTP stack (recommended)
//   0 = Raw TCP binary MQTT 3.1.1 to MQTT_BROKER_HOST:MQTT_BROKER_PORT
#define USE_HTTPS_INGEST      1
#define HTTPS_INGEST_URL      "https://track.rupra.co.ke/api/v1/telemetry/ingest"

// MQTT broker host & port (used when USE_HTTPS_INGEST == 0)
#define MQTT_BROKER_HOST      "20.74.242.202"
#define MQTT_BROKER_PORT      2354

// Leave empty ("") to auto-use the SIM7670G hardware IMEI (AT+CGSN),
// or set an explicit enrolled UUID (e.g., "FRD-1001").
#define DEVICE_UUID_OVERRIDE  ""

// REQUIRED: Paste the 32+ character telemetry secret from SimcomTrack enrollment
#ifndef TRACKER_DEVICE_SECRET
#define TRACKER_DEVICE_SECRET ""
#endif

// Reporting interval (keep <= 30000 ms for 60s MQTT keepalive)
#define TELEMETRY_INTERVAL_MS 5000UL

// ============================================================
// 2. Wemos LOLIN32 Lite Pinout & Hardware UART2
// ============================================================

#define PIN_MODEM_RX          16    // GPIO 16 -> SIM7670G TXD
#define PIN_MODEM_TX          17    // GPIO 17 -> SIM7670G RXD
#define PIN_MODEM_PWR         4     // Optional PWRKEY (-1 to disable)
#define PIN_BATTERY_ADC       -1    // Optional ADC pin e.g. 35 (-1 -> 100%)
#define PIN_LED               22    // LOLIN32 Lite onboard LED (active LOW)
#define LED_ON                LOW
#define LED_OFF               HIGH

#define MODEM_BAUD            115200UL
#define ModemSerial           Serial2

// ============================================================
// 3. Static Buffers & State Machine
// ============================================================

enum TrackerState {
  STATE_INIT = 0,
  STATE_LTE_CONNECT,
  STATE_GNSS_ENABLE,
  STATE_MQTT_CONNECT,
  STATE_ACTIVE_TRACKING,
  STATE_OFFLINE_RECOVERY
};

struct FixData {
  bool hasFix;
  char latStr[16];
  char lngStr[16];
  char speedStr[10];
  char headingStr[10];
};

static TrackerState g_state = STATE_INIT;
static char g_rxBuf[512];
static char g_jsonBuf[256];
static uint8_t g_pktBuf[320];

static char g_deviceId[24] = DEVICE_UUID_OVERRIDE;
static const char g_secret[] = TRACKER_DEVICE_SECRET;

static bool g_socketOpen = false;
static bool g_mqttConnected = false;
static uint16_t g_packetId = 1;
static unsigned long g_lastTelemetryMs = 0;
static unsigned long g_lastPingMs = 0;
static unsigned long g_lastRetryMs = 0;
static uint8_t g_pubFailCount = 0;

// ============================================================
// 4. Serial & AT Command Engine
// ============================================================

static void drainModem() {
  while (ModemSerial.available()) {
    ModemSerial.read();
  }
}

static uint16_t readModemUntil(const char* expected, uint16_t timeoutMs) {
  uint16_t idx = 0;
  g_rxBuf[0] = '\0';
  unsigned long start = millis();

  while (millis() - start < timeoutMs) {
    while (ModemSerial.available()) {
      char c = (char)ModemSerial.read();
      if (idx < sizeof(g_rxBuf) - 1) {
        g_rxBuf[idx++] = c;
        g_rxBuf[idx] = '\0';
      }
      if (expected != nullptr && strstr(g_rxBuf, expected) != nullptr) {
        return idx;
      }
    }
    delay(1);
  }
  return idx;
}

static bool sendAT(const char* cmd, const char* expected, uint16_t timeoutMs) {
  drainModem();
  ModemSerial.println(cmd);
  readModemUntil(expected, timeoutMs);
  return (expected == nullptr) || (strstr(g_rxBuf, expected) != nullptr);
}

static void pulseModemPower() {
  if (PIN_MODEM_PWR < 0) return;
  Serial.println("[MODEM] Pulsing PWRKEY...");
  digitalWrite(PIN_MODEM_PWR, HIGH);
  delay(1500);
  digitalWrite(PIN_MODEM_PWR, LOW);
  delay(3000);
}

static bool syncModem() {
  for (uint8_t i = 0; i < 4; i++) {
    if (sendAT("AT", "OK", 600)) return true;
    delay(300);
  }
  return false;
}

// ============================================================
// 5. Coordinate & Telemetry Parsers
// ============================================================

static void copyDecimalNormalized(const char* raw, bool negative, char* out, size_t outSize) {
  while (*raw == ' ') raw++;
  if (*raw == '-') {
    negative = true;
    raw++;
  }
  const char* dot = strchr(raw, '.');
  long whole = atol(raw);
  if (whole < 0) whole = -whole;

  uint32_t frac = 0;
  if (dot != nullptr) {
    uint32_t mul = 100000UL;
    for (const char* p = dot + 1; *p >= '0' && *p <= '9' && mul >= 1; p++) {
      frac += (uint32_t)(*p - '0') * mul;
      mul /= 10;
    }
  }
  snprintf(out, outSize, "%s%ld.%06lu", negative ? "-" : "", whole, (unsigned long)frac);
}

static void convertNmeaToDecimal(const char* raw, bool negative, char* out, size_t outSize) {
  const char* dot = strchr(raw, '.');
  long whole = atol(raw);
  long deg = whole / 100L;
  long minInt = whole % 100L;

  uint32_t minFrac = 0;
  if (dot != nullptr) {
    uint32_t mul = 100000UL;
    for (const char* p = dot + 1; *p >= '0' && *p <= '9' && mul >= 1; p++) {
      minFrac += (uint32_t)(*p - '0') * mul;
      mul /= 10;
    }
  }

  uint32_t totalMicroMin = (uint32_t)minInt * 1000000UL + minFrac;
  uint32_t microDeg = (totalMicroMin + 30UL) / 60UL;
  if (microDeg >= 1000000UL) {
    deg += microDeg / 1000000UL;
    microDeg %= 1000000UL;
  }

  snprintf(out, outSize, "%s%ld.%06lu", negative ? "-" : "", deg, (unsigned long)microDeg);
}

static void sanitizeFloatToken(const char* raw, const char* fallback, char* out, size_t outSize, float maxExclusive = -1.0f) {
  if (raw == nullptr || *raw == '\0') {
    snprintf(out, outSize, "%s", fallback);
    return;
  }
  float v = (float)atof(raw);
  if (v < 0.0f) v = 0.0f;
  if (maxExclusive > 0.0f && v >= maxExclusive) v = 0.0f;
  snprintf(out, outSize, "%.1f", v);
}

static uint8_t splitCSV(char* line, char** tokens, uint8_t maxTokens) {
  uint8_t count = 0;
  char* p = line;
  tokens[count++] = p;
  while (*p && count < maxTokens) {
    if (*p == ',' || *p == '\r' || *p == '\n') {
      char sep = *p;
      *p = '\0';
      if (sep != ',') break;
      tokens[count++] = p + 1;
    }
    p++;
  }
  return count;
}

static bool parseCGNSSINFO(FixData& fix) {
  if (!sendAT("AT+CGNSSINFO", "OK", 1000)) return false;
  char* p = strstr(g_rxBuf, "+CGNSSINFO:");
  if (!p) return false;
  p += 11;
  while (*p == ' ') p++;

  char* tokens[20] = {nullptr};
  uint8_t count = splitCSV(p, tokens, 20);

  // 5-constellation decimal degrees: tokens[5..8], speed=12, heading=13
  if (count >= 9 && tokens[5] && strchr(tokens[5], '.') && tokens[6] &&
      (tokens[6][0] == 'N' || tokens[6][0] == 'S') &&
      tokens[7] && strchr(tokens[7], '.') && tokens[8] &&
      (tokens[8][0] == 'E' || tokens[8][0] == 'W')) {
    copyDecimalNormalized(tokens[5], tokens[6][0] == 'S', fix.latStr, sizeof(fix.latStr));
    copyDecimalNormalized(tokens[7], tokens[8][0] == 'W', fix.lngStr, sizeof(fix.lngStr));
    sanitizeFloatToken(count > 12 ? tokens[12] : nullptr, "0.0", fix.speedStr, sizeof(fix.speedStr));
    sanitizeFloatToken(count > 13 ? tokens[13] : nullptr, "0.0", fix.headingStr, sizeof(fix.headingStr), 360.0f);
    fix.hasFix = true;
    return true;
  }

  // 4-constellation DDMM.MMMMMM: tokens[4..7], speed=11, heading=12
  if (count >= 8 && tokens[4] && strchr(tokens[4], '.') && tokens[5] &&
      (tokens[5][0] == 'N' || tokens[5][0] == 'S') &&
      tokens[6] && strchr(tokens[6], '.') && tokens[7] &&
      (tokens[7][0] == 'E' || tokens[7][0] == 'W')) {
    convertNmeaToDecimal(tokens[4], tokens[5][0] == 'S', fix.latStr, sizeof(fix.latStr));
    convertNmeaToDecimal(tokens[6], tokens[7][0] == 'W', fix.lngStr, sizeof(fix.lngStr));
    sanitizeFloatToken(count > 11 ? tokens[11] : nullptr, "0.0", fix.speedStr, sizeof(fix.speedStr));
    sanitizeFloatToken(count > 12 ? tokens[12] : nullptr, "0.0", fix.headingStr, sizeof(fix.headingStr), 360.0f);
    fix.hasFix = true;
    return true;
  }

  return false;
}

static bool parseCGNSINF(FixData& fix) {
  if (!sendAT("AT+CGNSINF", "OK", 1000)) return false;
  char* p = strstr(g_rxBuf, "+CGNSINF:");
  if (!p) return false;
  p += 9;
  while (*p == ' ') p++;

  char* tokens[16] = {nullptr};
  uint8_t count = splitCSV(p, tokens, 16);
  if (count < 8 || !tokens[1] || tokens[1][0] != '1') return false;
  if (!tokens[3] || !strchr(tokens[3], '.') || !tokens[4] || !strchr(tokens[4], '.')) return false;

  copyDecimalNormalized(tokens[3], false, fix.latStr, sizeof(fix.latStr));
  copyDecimalNormalized(tokens[4], false, fix.lngStr, sizeof(fix.lngStr));
  sanitizeFloatToken(tokens[6], "0.0", fix.speedStr, sizeof(fix.speedStr));
  sanitizeFloatToken(tokens[7], "0.0", fix.headingStr, sizeof(fix.headingStr), 360.0f);
  fix.hasFix = true;
  return true;
}

static void readGNSS(FixData& fix) {
  fix.hasFix = false;
  strcpy(fix.latStr, "0.000000");
  strcpy(fix.lngStr, "0.000000");
  strcpy(fix.speedStr, "0.0");
  strcpy(fix.headingStr, "0.0");

  if (!parseCGNSSINFO(fix)) {
    parseCGNSINF(fix);
  }
}

static int readRSSI() {
  if (!sendAT("AT+CSQ", "OK", 800)) return -113;
  char* p = strstr(g_rxBuf, "+CSQ:");
  if (!p) return -113;
  int raw = atoi(p + 5);
  if (raw < 0 || raw > 31) return -113;
  return -113 + (raw * 2);
}

static int readBatteryPercent() {
  if (PIN_BATTERY_ADC < 0) return 100;
  int raw = analogRead(PIN_BATTERY_ADC);
  float pinV = (raw / 4095.0f) * 3.3f;
  float batV = pinV * 2.0f;
  int pct = (int)(((batV - 3.2f) / 1.0f) * 100.0f);
  return constrain(pct, 0, 100);
}

// ============================================================
// 6. SIM7670G TCP Socket + Binary MQTT 3.1.1
// ============================================================

static void closeTCP() {
  sendAT("AT+CIPCLOSE=0", "OK", 2000);
  g_socketOpen = false;
  g_mqttConnected = false;
}

static bool openTCP() {
  if (!sendAT("AT+NETOPEN?", "+NETOPEN: 1", 1500)) {
    sendAT("AT+NETOPEN", "OK", 10000);
    delay(500);
  }

  sendAT("AT+CIPCLOSE=0", "OK", 1000);

  char cmd[96];
  snprintf(cmd, sizeof(cmd), "AT+CIPOPEN=0,\"TCP\",\"%s\",%u",
           MQTT_BROKER_HOST, (unsigned)MQTT_BROKER_PORT);
  drainModem();
  ModemSerial.println(cmd);

  unsigned long start = millis();
  uint16_t idx = 0;
  g_rxBuf[0] = '\0';
  while (millis() - start < 20000UL) {
    while (ModemSerial.available()) {
      char c = (char)ModemSerial.read();
      if (idx < sizeof(g_rxBuf) - 1) {
        g_rxBuf[idx++] = c;
        g_rxBuf[idx] = '\0';
      }
      if (strstr(g_rxBuf, "+CIPOPEN: 0,0") != nullptr) {
        g_socketOpen = true;
        return true;
      }
      char* err = strstr(g_rxBuf, "+CIPOPEN: 0,");
      if (err != nullptr && strchr(err, '\n') != nullptr) {
        g_socketOpen = false;
        return false;
      }
    }
    delay(1);
  }
  return false;
}

static bool sendTCPBytes(const uint8_t* data, size_t len) {
  if (!g_socketOpen) return false;
  char cmd[28];
  snprintf(cmd, sizeof(cmd), "AT+CIPSEND=0,%u", (unsigned)len);
  if (!sendAT(cmd, ">", 5000)) {
    g_socketOpen = false;
    g_mqttConnected = false;
    return false;
  }

  ModemSerial.write(data, len);
  readModemUntil("+CIPSEND:", 8000);
  if (strstr(g_rxBuf, "+CIPSEND:") == nullptr || strstr(g_rxBuf, "ERROR") != nullptr) {
    g_socketOpen = false;
    g_mqttConnected = false;
    return false;
  }
  return true;
}

static uint16_t readRawModemBytes(uint16_t timeoutMs) {
  uint16_t idx = 0;
  unsigned long start = millis();
  while (millis() - start < timeoutMs) {
    while (ModemSerial.available()) {
      uint8_t b = (uint8_t)ModemSerial.read();
      if (idx < sizeof(g_rxBuf)) {
        g_rxBuf[idx++] = (char)b;
      }
    }
    delay(1);
  }
  return idx;
}

static void mqttAppendStr(uint8_t* buf, size_t& idx, const char* s) {
  uint16_t len = (uint16_t)strlen(s);
  buf[idx++] = (uint8_t)(len >> 8);
  buf[idx++] = (uint8_t)(len & 0xFF);
  memcpy(&buf[idx], s, len);
  idx += len;
}

static size_t mqttEncodeRemLen(uint8_t* out, size_t val) {
  size_t i = 0;
  do {
    uint8_t enc = (uint8_t)(val % 128);
    val /= 128;
    if (val > 0) enc |= 128;
    out[i++] = enc;
  } while (val > 0);
  return i;
}

static bool connectMQTT() {
  g_mqttConnected = false;

  if (strlen(g_secret) < 32) {
    Serial.println("[ERR] Set TRACKER_DEVICE_SECRET (>=32 chars) before connecting.");
    return false;
  }

  if (!g_socketOpen && !openTCP()) {
    Serial.println("[MQTT] TCP open failed.");
    return false;
  }

  char clientId[36];
  snprintf(clientId, sizeof(clientId), "LOLIN32_%s", g_deviceId);

  uint8_t* body = (uint8_t*)g_rxBuf;
  size_t bIdx = 0;
  mqttAppendStr(body, bIdx, "MQTT");
  body[bIdx++] = 0x04;
  body[bIdx++] = 0xC2;
  body[bIdx++] = 0x00;
  body[bIdx++] = 0x3C;
  mqttAppendStr(body, bIdx, clientId);
  mqttAppendStr(body, bIdx, g_deviceId);
  mqttAppendStr(body, bIdx, g_secret);

  size_t pIdx = 0;
  g_pktBuf[pIdx++] = 0x10;
  pIdx += mqttEncodeRemLen(&g_pktBuf[pIdx], bIdx);
  if (pIdx + bIdx > sizeof(g_pktBuf)) return false;
  memcpy(&g_pktBuf[pIdx], body, bIdx);
  pIdx += bIdx;

  if (!sendTCPBytes(g_pktBuf, pIdx)) return false;

  unsigned long start = millis();
  while (millis() - start < 10000UL) {
    uint16_t n = readRawModemBytes(500);
    for (uint16_t i = 0; i + 3 < n; i++) {
      if ((uint8_t)g_rxBuf[i] == 0x20 && (uint8_t)g_rxBuf[i + 1] == 0x02) {
        if ((uint8_t)g_rxBuf[i + 3] == 0x00) {
          g_mqttConnected = true;
          g_lastPingMs = millis();
          Serial.println("[MQTT] CONNACK OK");
          return true;
        }
        Serial.println("[MQTT] Broker rejected credentials.");
        closeTCP();
        return false;
      }
    }
  }

  Serial.println("[MQTT] CONNACK timeout.");
  closeTCP();
  return false;
}

static bool subscribeCommandsMQTT() {
  if (!g_mqttConnected) return false;
  char topic[48];
  snprintf(topic, sizeof(topic), "trackers/%s/commands", g_deviceId);

  uint16_t id = g_packetId++;
  uint8_t* body = (uint8_t*)g_rxBuf;
  size_t bIdx = 0;
  body[bIdx++] = (uint8_t)(id >> 8);
  body[bIdx++] = (uint8_t)(id & 0xFF);
  mqttAppendStr(body, bIdx, topic);
  body[bIdx++] = 0x00;

  size_t pIdx = 0;
  g_pktBuf[pIdx++] = 0x82;
  pIdx += mqttEncodeRemLen(&g_pktBuf[pIdx], bIdx);
  memcpy(&g_pktBuf[pIdx], body, bIdx);
  pIdx += bIdx;

  if (!sendTCPBytes(g_pktBuf, pIdx)) return false;

  unsigned long start = millis();
  while (millis() - start < 4000UL) {
    uint16_t n = readRawModemBytes(400);
    for (uint16_t i = 0; i + 4 < n; i++) {
      if ((uint8_t)g_rxBuf[i] == 0x90) return true;
    }
  }
  return true;
}

static bool publishTelemetryMQTT(const char* payloadJson) {
  if (!g_mqttConnected) return false;
  char topic[48];
  snprintf(topic, sizeof(topic), "trackers/%s/telemetry", g_deviceId);

  size_t tLen = strlen(topic);
  size_t payLen = strlen(payloadJson);
  size_t remLen = 2 + tLen + payLen;

  size_t pIdx = 0;
  g_pktBuf[pIdx++] = 0x30;
  pIdx += mqttEncodeRemLen(&g_pktBuf[pIdx], remLen);
  if (pIdx + remLen > sizeof(g_pktBuf)) return false;

  g_pktBuf[pIdx++] = (uint8_t)(tLen >> 8);
  g_pktBuf[pIdx++] = (uint8_t)(tLen & 0xFF);
  memcpy(&g_pktBuf[pIdx], topic, tLen);
  pIdx += tLen;
  memcpy(&g_pktBuf[pIdx], payloadJson, payLen);
  pIdx += payLen;

  return sendTCPBytes(g_pktBuf, pIdx);
}

static bool configureSSL() {
  sendAT("AT+CSSLCFG=\"sslversion\",0,4", "OK", 1000);
  sendAT("AT+CSSLCFG=\"authmode\",0,0", "OK", 1000);
  return sendAT("AT+CSSLCFG=\"enableSNI\",0,1", "OK", 1000);
}

static bool publishTelemetryHTTPS(const char* payloadJson) {
  if (strlen(g_secret) < 32) {
    Serial.println("[ERR] Set TRACKER_DEVICE_SECRET (>=32 chars) before connecting.");
    return false;
  }

  if (!sendAT("AT+HTTPINIT", "OK", 2000)) {
    sendAT("AT+HTTPTERM", "OK", 1500);
    if (!sendAT("AT+HTTPINIT", "OK", 2000)) {
      Serial.println("[HTTPS] HTTPINIT failed.");
      return false;
    }
  }

  bool ok = false;
  char cmd[128];
  sendAT("AT+HTTPPARA=\"SSLCFG\",0", "OK", 1000);
  snprintf(cmd, sizeof(cmd), "AT+HTTPPARA=\"URL\",\"%s\"", HTTPS_INGEST_URL);
  if (!sendAT(cmd, "OK", 1500)) goto cleanup;
  if (!sendAT("AT+HTTPPARA=\"CONTENT\",\"application/json\"", "OK", 1000)) goto cleanup;

  snprintf(cmd, sizeof(cmd), "AT+HTTPDATA=%u,5000", (unsigned)strlen(payloadJson));
  if (!sendAT(cmd, "DOWNLOAD", 3000)) goto cleanup;
  drainModem();
  ModemSerial.print(payloadJson);
  if (readModemUntil("OK", 5000) == 0 || strstr(g_rxBuf, "OK") == nullptr) goto cleanup;

  if (!sendAT("AT+HTTPACTION=1", "OK", 3000)) goto cleanup;
  if (readModemUntil("+HTTPACTION:", 15000) > 0) {
    unsigned long tailStart = millis();
    uint16_t len = (uint16_t)strlen(g_rxBuf);
    while (millis() - tailStart < 300UL && len < sizeof(g_rxBuf) - 1) {
      if (ModemSerial.available()) {
        char c = (char)ModemSerial.read();
        g_rxBuf[len++] = c;
        g_rxBuf[len] = '\0';
        if (c == '\n') break;
      } else {
        delay(1);
      }
    }
  }
  if (const char* p = strstr(g_rxBuf, "+HTTPACTION:")) {
    int method = 0, status = 0;
    if (sscanf(p, "+HTTPACTION: %d,%d", &method, &status) == 2 ||
        sscanf(p, "+HTTPACTION:%d,%d", &method, &status) == 2) {
      Serial.printf("[HTTPS] HTTP status=%d\n", status);
      ok = (status >= 200 && status < 300);
    }
  } else {
    Serial.println("[HTTPS] HTTPACTION timeout.");
  }

cleanup:
  sendAT("AT+HTTPTERM", "OK", 1500);
  return ok;
}

static void pollModemEvents() {
  if (!ModemSerial.available()) return;
  uint16_t n = readRawModemBytes(20);
  if (n > 0) {
    g_rxBuf[(n < sizeof(g_rxBuf)) ? n : sizeof(g_rxBuf) - 1] = '\0';
    if (strstr(g_rxBuf, "+IPCLOSE") != nullptr || strstr(g_rxBuf, "+CIPCLOSE") != nullptr) {
      g_socketOpen = false;
      g_mqttConnected = false;
    }
  }
}

// ============================================================
// 7. Hardware & Lifecycle Actions
// ============================================================

static bool queryHardwareIMEI() {
  if (strlen(g_deviceId) > 0) return true;

  if (!sendAT("AT+CGSN", "OK", 1000)) return false;
  for (uint16_t i = 0; g_rxBuf[i]; i++) {
    if (g_rxBuf[i] >= '0' && g_rxBuf[i] <= '9') {
      uint8_t len = 0;
      while (g_rxBuf[i + len] >= '0' && g_rxBuf[i + len] <= '9' && len < 20) {
        len++;
      }
      if (len >= 14) {
        memcpy(g_deviceId, &g_rxBuf[i], len);
        g_deviceId[len] = '\0';
        return true;
      }
      i += len;
    }
  }
  return false;
}

static bool initLTE() {
  sendAT("ATE0", "OK", 800);
  sendAT("AT+CMEE=2", "OK", 800);

  if (!sendAT("AT+CPIN?", "READY", 2000)) {
    Serial.println("[LTE] SIM not ready.");
    return false;
  }

  char apnCmd[64];
  snprintf(apnCmd, sizeof(apnCmd), "AT+CGDCONT=1,\"IP\",\"%s\"", CELLULAR_APN);
  sendAT(apnCmd, "OK", 2000);
  sendAT("AT+CGATT=1", "OK", 10000);
  sendAT("AT+CGACT=1,1", "OK", 8000);

  if (!sendAT("AT+CEREG?", "OK", 2000)) return false;
  return (strstr(g_rxBuf, ",1") != nullptr || strstr(g_rxBuf, ",5") != nullptr);
}

static void enableGNSS() {
  if (!sendAT("AT+CGNSSPWR=1", "OK", 2000)) {
    sendAT("AT+CGNSPWR=1", "OK", 2000);
  }
  sendAT("AT+CGNSSMODE=15", "OK", 800);
  sendAT("AT+CAGPS", "OK", 1500);
}

static void transmitTelemetryCycle() {
  digitalWrite(PIN_LED, LED_ON);

  FixData fix;
  readGNSS(fix);
  int rssi = readRSSI();
  int battery = readBatteryPercent();

  int n = snprintf(
    g_jsonBuf,
    sizeof(g_jsonBuf),
    "{\"deviceId\":\"%s\",\"secret\":\"%s\",\"timestamp\":0,"
    "\"latitude\":%s,\"longitude\":%s,\"speed\":%s,\"heading\":%s,"
    "\"battery\":%d,\"signal\":%d,\"has_fix\":%s}",
    g_deviceId,
    g_secret,
    fix.latStr,
    fix.lngStr,
    fix.speedStr,
    fix.headingStr,
    battery,
    rssi,
    fix.hasFix ? "true" : "false"
  );

  if (n > 0 && (size_t)n < sizeof(g_jsonBuf)) {
    Serial.printf("[TELEMETRY] fix=%s lat=%s lng=%s rssi=%d\n",
                  fix.hasFix ? "true" : "false", fix.latStr, fix.lngStr, rssi);
#if USE_HTTPS_INGEST
    if (publishTelemetryHTTPS(g_jsonBuf)) {
      g_pubFailCount = 0;
      Serial.println("[HTTPS] Telemetry delivered.");
    } else {
      g_pubFailCount++;
      Serial.println("[HTTPS] Publish failed.");
      if (g_pubFailCount >= 3) {
        g_state = STATE_OFFLINE_RECOVERY;
      }
    }
#else
    if (publishTelemetryMQTT(g_jsonBuf)) {
      g_pubFailCount = 0;
      g_lastPingMs = millis();
      Serial.println("[MQTT] Telemetry delivered.");
    } else {
      g_pubFailCount++;
      Serial.println("[MQTT] Publish failed.");
      if (g_pubFailCount >= 2) {
        closeTCP();
        g_state = STATE_OFFLINE_RECOVERY;
      }
    }
#endif
  }

  digitalWrite(PIN_LED, LED_OFF);
}

// ============================================================
// 8. Setup & Main State Machine
// ============================================================

void setup() {
  pinMode(PIN_LED, OUTPUT);
  digitalWrite(PIN_LED, LED_OFF);
  if (PIN_MODEM_PWR >= 0) {
    pinMode(PIN_MODEM_PWR, OUTPUT);
    digitalWrite(PIN_MODEM_PWR, LOW);
  }
  if (PIN_BATTERY_ADC >= 0) {
    analogReadResolution(12);
  }

  Serial.begin(115200);
  delay(800);
  Serial.println("\n=== SIMCOMTRACK Wemos LOLIN32 Lite + SIM7670G ===");

  ModemSerial.begin(MODEM_BAUD, SERIAL_8N1, PIN_MODEM_RX, PIN_MODEM_TX);
  delay(500);
  g_state = STATE_INIT;
}

void loop() {
  unsigned long now = millis();

  if (g_mqttConnected) {
    pollModemEvents();
    if (now - g_lastPingMs >= 25000UL) {
      static const uint8_t ping[2] = {0xC0, 0x00};
      if (sendTCPBytes(ping, 2)) {
        g_lastPingMs = now;
      }
    }
  }

  switch (g_state) {
    case STATE_INIT:
      if (!syncModem()) {
        pulseModemPower();
      } else if (queryHardwareIMEI()) {
        Serial.printf("[MODEM] Device ID: %s\n", g_deviceId);
        g_state = STATE_LTE_CONNECT;
      } else {
        delay(1000);
      }
      break;

    case STATE_LTE_CONNECT:
      if (initLTE()) {
        Serial.println("[LTE] Registered.");
        g_state = STATE_GNSS_ENABLE;
      } else {
        delay(3000);
      }
      break;

    case STATE_GNSS_ENABLE:
      enableGNSS();
      Serial.println("[GNSS] Enabled.");
      g_state = STATE_MQTT_CONNECT;
      break;

    case STATE_MQTT_CONNECT:
#if USE_HTTPS_INGEST
      if (strlen(g_secret) < 32) {
        Serial.println("[ERR] Set TRACKER_DEVICE_SECRET (>=32 chars) before connecting.");
        delay(5000);
      } else {
        configureSSL();
        g_pubFailCount = 0;
        g_lastTelemetryMs = now - TELEMETRY_INTERVAL_MS;
        g_state = STATE_ACTIVE_TRACKING;
      }
#else
      if (connectMQTT()) {
        subscribeCommandsMQTT();
        g_pubFailCount = 0;
        g_lastTelemetryMs = now - TELEMETRY_INTERVAL_MS;
        g_state = STATE_ACTIVE_TRACKING;
      } else {
        delay(5000);
      }
#endif
      break;

    case STATE_ACTIVE_TRACKING:
#if !USE_HTTPS_INGEST
      if (!g_mqttConnected || !g_socketOpen) {
        g_state = STATE_OFFLINE_RECOVERY;
        break;
      }
#endif
      if (now - g_lastTelemetryMs >= TELEMETRY_INTERVAL_MS) {
        g_lastTelemetryMs = now;
        transmitTelemetryCycle();
      }
      break;

    case STATE_OFFLINE_RECOVERY:
      if (now - g_lastRetryMs >= 8000UL) {
        g_lastRetryMs = now;
        if (!sendAT("AT+CEREG?", "OK", 1500) ||
            (strstr(g_rxBuf, ",1") == nullptr && strstr(g_rxBuf, ",5") == nullptr)) {
          g_state = STATE_LTE_CONNECT;
#if USE_HTTPS_INGEST
        } else {
          configureSSL();
          g_pubFailCount = 0;
          g_state = STATE_ACTIVE_TRACKING;
        }
#else
        } else if (connectMQTT()) {
          subscribeCommandsMQTT();
          g_pubFailCount = 0;
          g_state = STATE_ACTIVE_TRACKING;
        }
#endif
      }
      break;
  }

  delay(20);
}
