/**
 * @file arduino_tracker.ino
 * @brief Standalone SIM7670G LTE/GNSS MQTT Tracker for Arduino Nano / Micro
 *
 * Ported from the verified ESP32-S3 (`firmware/`) and PC (`module_app/`)
 * implementations to fit comfortably inside the Arduino Nano's 2 KB SRAM:
 *   - Zero dynamic `String` allocations in `loop()` (static char buffers)
 *   - Full LTE PDP setup: AT+CGDCONT, AT+CGATT=1, AT+CGACT=1,1, AT+NETOPEN
 *   - Binary MQTT 3.1.1 over AT+CIPOPEN / AT+CIPSEND (same as ESP32 SimpleMQTT)
 *   - Dual GNSS parser: AT+CGNSSINFO (4- & 5-constellation) + AT+CGNSINF fallback
 *   - Integer microdegree math (preserves 6 decimal places on 8-bit AVR)
 *
 * Recommended Arduino Nano Wiring (Hardware UART - Option A):
 *   Nano RX0 (Pin 0) <--- SIM7670G TXD (3.3V)
 *   Nano TX1 (Pin 1) ---> [1kΩ] ---> SIM7670G RXD (3.3V safe)
 *                            |
 *                          [2kΩ]
 *                            |
 *                           GND
 *   Nano D4           ---> SIM7670G PWRKEY (optional; only pulsed if AT fails)
 *   Nano GND          <--> SIM7670G GND <--> 5V/2-3A External PSU GND
 *   Nano 5V           <--> SIM7670G 5V  <--> 5V/2-3A External PSU +5V
 *   Nano D13          ---> Built-in Status LED (blinks on publish)
 *
 * NOTE: On classic Arduino Nano, silkscreen labels are `RX0` and `TX1`.
 *       Unplug `RX0` and `TX1` while flashing in Arduino IDE, then reconnect.
 */

#include <Arduino.h>
#include <avr/pgmspace.h>
#include <stdlib.h>
#include <string.h>

// ============================================================
// 1. User Configuration (Edit Before Flashing)
// ============================================================

// Cellular APN for your SIM card (e.g., "safaricom", "internet", "airtelgprs")
#define CELLULAR_APN          "internet"

// MQTT broker host & port (matches ESP32 firmware/include/config.h)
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

// Optional battery ADC pin (-1 to report 100% when externally powered)
#define PIN_BATTERY_ADC       -1

// Optional PWRKEY pin to wake modules that do not auto-boot (-1 to disable)
#define PIN_MODEM_PWR         4
#define PIN_LED               13

// ============================================================
// 2. Serial Port Configuration
// ============================================================
// 1 = Hardware Serial (D0/D1 @ 115200) — Recommended for Nano reliability.
//     Unplug D0/D1 when uploading sketches, then reconnect.
// 0 = SoftwareSerial (D8 RX, D7 TX @ 19200) — Keeps USB Serial Monitor free.
#define USE_HARDWARE_SERIAL   1

#if defined(__AVR_ATmega32U4__) || defined(ARDUINO_AVR_NANO_EVERY)
  #define ModemSerial Serial1
  #define MODEM_BAUD  115200UL
  #define HAS_DEBUG_SERIAL 1
#elif defined(__AVR_ATmega328P__)
  #if USE_HARDWARE_SERIAL
    #define ModemSerial Serial
    #define MODEM_BAUD  115200UL
    #define HAS_DEBUG_SERIAL 0
  #else
    #include <SoftwareSerial.h>
    SoftwareSerial modemSerial(8, 7); // RX = D8, TX = D7
    #define ModemSerial modemSerial
    #define MODEM_BAUD  19200UL
    #define HAS_DEBUG_SERIAL 1
  #endif
#else
  #define ModemSerial Serial1
  #define MODEM_BAUD  115200UL
  #define HAS_DEBUG_SERIAL 1
#endif

#if HAS_DEBUG_SERIAL
  #define DBG_PRINT(x)    Serial.print(x)
  #define DBG_PRINTLN(x)  Serial.println(x)
#else
  #define DBG_PRINT(x)
  #define DBG_PRINTLN(x)
#endif

// ============================================================
// 3. Static Buffers & State Machine (Zero Heap Allocation)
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
  char latStr[16];     // e.g. "-1.286389"
  char lngStr[16];     // e.g. "36.817223"
  char speedStr[10];   // km/h, e.g. "12.4"
  char headingStr[10]; // degrees 0..359.9
};

static TrackerState g_state = STATE_INIT;
static char g_rxBuf[320];
static char g_jsonBuf[220];
static uint8_t g_pktBuf[270];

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
// 4. Low-Memory Serial & AT Engine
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
  }
  return idx;
}

static bool sendAT(const __FlashStringHelper* cmd, const char* expected, uint16_t timeoutMs) {
  drainModem();
  ModemSerial.println(cmd);
  readModemUntil(expected, timeoutMs);
  return (expected == nullptr) || (strstr(g_rxBuf, expected) != nullptr);
}

static bool sendATStr(const char* cmd, const char* expected, uint16_t timeoutMs) {
  drainModem();
  ModemSerial.println(cmd);
  readModemUntil(expected, timeoutMs);
  return (expected == nullptr) || (strstr(g_rxBuf, expected) != nullptr);
}

static void pulseModemPower() {
  if (PIN_MODEM_PWR < 0) return;
  DBG_PRINTLN(F("[MODEM] Pulsing PWRKEY..."));
  digitalWrite(PIN_MODEM_PWR, HIGH);
  delay(1500);
  digitalWrite(PIN_MODEM_PWR, LOW);
  delay(3000);
}

static bool syncModemBaud() {
  for (uint8_t i = 0; i < 4; i++) {
    if (sendAT(F("AT"), "OK", 600)) return true;
    delay(300);
  }

#if defined(__AVR_ATmega328P__) && !USE_HARDWARE_SERIAL
  // Stock SIM7670G defaults to 115200; step it down once to 19200 for SoftwareSerial.
  DBG_PRINTLN(F("[MODEM] Probing 115200 to switch baud -> 19200..."));
  ModemSerial.end();
  ModemSerial.begin(115200UL);
  delay(100);
  if (sendAT(F("AT"), "OK", 600)) {
    sendAT(F("AT+IPR=19200"), "OK", 800);
    sendAT(F("AT&W"), "OK", 800);
  }
  ModemSerial.end();
  ModemSerial.begin(MODEM_BAUD);
  delay(200);
  return sendAT(F("AT"), "OK", 800);
#else
  return false;
#endif
}

// ============================================================
// 5. Coordinate & Telemetry Parsers (8-bit AVR Precision Safe)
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
  snprintf_P(out, outSize, PSTR("%s%ld.%06lu"), negative ? "-" : "", whole, (unsigned long)frac);
}

static void convertNmeaToDecimal(const char* raw, bool negative, char* out, size_t outSize) {
  // Format: DDMM.MMMMMM or DDDMM.MMMMMM -> integer microdegrees (no 32-bit float loss)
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

  snprintf_P(out, outSize, PSTR("%s%ld.%06lu"), negative ? "-" : "", deg, (unsigned long)microDeg);
}

static void sanitizeFloatToken(const char* raw, const char* fallback, char* out, size_t outSize, float maxExclusive = -1.0f) {
  if (raw == nullptr || *raw == '\0') {
    strncpy(out, fallback, outSize - 1);
    out[outSize - 1] = '\0';
    return;
  }
  float v = (float)atof(raw);
  if (v < 0.0f) v = 0.0f;
  if (maxExclusive > 0.0f && v >= maxExclusive) v = 0.0f;
  dtostrf(v, 1, 1, out);
  char* s = out;
  while (*s == ' ') s++;
  if (s != out) memmove(out, s, strlen(s) + 1);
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
  if (!sendAT(F("AT+CGNSSINFO"), "OK", 1000)) return false;
  char* p = strstr(g_rxBuf, "+CGNSSINFO:");
  if (!p) return false;
  p += 11;
  while (*p == ' ') p++;

  char* tokens[20] = {nullptr};
  uint8_t count = splitCSV(p, tokens, 20);

  // 5-constellation SIM7670G firmware: decimal degrees at tokens[5..8], speed=12, heading=13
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

  // 4-constellation firmware: DDMM.MMMMMM at tokens[4..7], speed=11, heading=12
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
  if (!sendAT(F("AT+CGNSINF"), "OK", 1000)) return false;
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
  if (!sendAT(F("AT+CSQ"), "OK", 800)) return -113;
  char* p = strstr(g_rxBuf, "+CSQ:");
  if (!p) return -113;
  int raw = atoi(p + 5);
  if (raw < 0 || raw > 31) return -113;
  return -113 + (raw * 2);
}

static int readBatteryPercent() {
  if (PIN_BATTERY_ADC < 0) return 100;
  int raw = analogRead(PIN_BATTERY_ADC);
  long pct = ((long)raw * 100L) / 1023L;
  if (pct < 0) pct = 0;
  if (pct > 100) pct = 100;
  return (int)pct;
}

// ============================================================
// 6. SIM7670G TCP Socket + Binary MQTT 3.1.1 (Same as ESP32)
// ============================================================

static void closeTCP() {
  sendAT(F("AT+CIPCLOSE=0"), "OK", 2000);
  g_socketOpen = false;
  g_mqttConnected = false;
}

static bool openTCP() {
  if (!sendAT(F("AT+NETOPEN?"), "+NETOPEN: 1", 1500)) {
    sendAT(F("AT+NETOPEN"), "OK", 10000);
    delay(500);
  }

  sendAT(F("AT+CIPCLOSE=0"), "OK", 1000);

  char cmd[96];
  snprintf_P(cmd, sizeof(cmd), PSTR("AT+CIPOPEN=0,\"TCP\",\"%s\",%u"),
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
  }
  return false;
}

static bool sendTCPBytes(const uint8_t* data, size_t len) {
  if (!g_socketOpen) return false;
  char cmd[28];
  snprintf_P(cmd, sizeof(cmd), PSTR("AT+CIPSEND=0,%u"), (unsigned)len);
  if (!sendATStr(cmd, ">", 5000)) {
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
    DBG_PRINTLN(F("[ERR] Set TRACKER_DEVICE_SECRET (>=32 chars) before connecting."));
    return false;
  }

  if (!g_socketOpen && !openTCP()) {
    DBG_PRINTLN(F("[MQTT] TCP open failed."));
    return false;
  }

  char clientId[36];
  snprintf_P(clientId, sizeof(clientId), PSTR("NANO_%s"), g_deviceId);

  // Build MQTT 3.1.1 CONNECT body into g_rxBuf temporarily (clean buffer reuse)
  uint8_t* body = (uint8_t*)g_rxBuf;
  size_t bIdx = 0;
  mqttAppendStr(body, bIdx, "MQTT");
  body[bIdx++] = 0x04; // Protocol level 3.1.1
  body[bIdx++] = 0xC2; // CleanSession + Username + Password
  body[bIdx++] = 0x00;
  body[bIdx++] = 0x3C; // Keepalive = 60s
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

  // Wait for CONNACK (0x20 0x02 .. 0x00)
  unsigned long start = millis();
  while (millis() - start < 10000UL) {
    uint16_t n = readRawModemBytes(500);
    for (uint16_t i = 0; i + 3 < n; i++) {
      if ((uint8_t)g_rxBuf[i] == 0x20 && (uint8_t)g_rxBuf[i + 1] == 0x02) {
        if ((uint8_t)g_rxBuf[i + 3] == 0x00) {
          g_mqttConnected = true;
          g_lastPingMs = millis();
          DBG_PRINTLN(F("[MQTT] CONNACK OK"));
          return true;
        }
        DBG_PRINTLN(F("[MQTT] Broker rejected credentials."));
        closeTCP();
        return false;
      }
    }
  }

  DBG_PRINTLN(F("[MQTT] CONNACK timeout."));
  closeTCP();
  return false;
}

static bool subscribeCommandsMQTT() {
  if (!g_mqttConnected) return false;
  char topic[48];
  snprintf_P(topic, sizeof(topic), PSTR("trackers/%s/commands"), g_deviceId);

  uint16_t id = g_packetId++;
  uint8_t* body = (uint8_t*)g_rxBuf;
  size_t bIdx = 0;
  body[bIdx++] = (uint8_t)(id >> 8);
  body[bIdx++] = (uint8_t)(id & 0xFF);
  mqttAppendStr(body, bIdx, topic);
  body[bIdx++] = 0x00; // QoS 0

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
      if ((uint8_t)g_rxBuf[i] == 0x90) {
        return true;
      }
    }
  }
  return true; // Non-fatal if SUBACK arrived inside +IPD
}

static bool publishTelemetryMQTT(const char* payloadJson) {
  if (!g_mqttConnected) return false;
  char topic[48];
  snprintf_P(topic, sizeof(topic), PSTR("trackers/%s/telemetry"), g_deviceId);

  size_t tLen = strlen(topic);
  size_t payLen = strlen(payloadJson);
  size_t remLen = 2 + tLen + payLen;

  size_t pIdx = 0;
  g_pktBuf[pIdx++] = 0x30; // PUBLISH QoS 0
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
  if (strlen(g_deviceId) > 0) return true; // Override configured

  if (!sendAT(F("AT+CGSN"), "OK", 1000)) return false;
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
  sendAT(F("ATE0"), "OK", 800);
  sendAT(F("AT+CMEE=2"), "OK", 800);

  if (!sendAT(F("AT+CPIN?"), "READY", 2000)) {
    DBG_PRINTLN(F("[LTE] SIM not ready."));
    return false;
  }

  char apnCmd[64];
  snprintf_P(apnCmd, sizeof(apnCmd), PSTR("AT+CGDCONT=1,\"IP\",\"%s\""), CELLULAR_APN);
  sendATStr(apnCmd, "OK", 2000);
  sendAT(F("AT+CGATT=1"), "OK", 10000);
  sendAT(F("AT+CGACT=1,1"), "OK", 8000);

  if (!sendAT(F("AT+CEREG?"), "OK", 2000)) return false;
  return (strstr(g_rxBuf, ",1") != nullptr || strstr(g_rxBuf, ",5") != nullptr);
}

static void enableGNSS() {
  if (!sendAT(F("AT+CGNSSPWR=1"), "OK", 2000)) {
    sendAT(F("AT+CGNSPWR=1"), "OK", 2000);
  }
  sendAT(F("AT+CGNSSMODE=15"), "OK", 800);
  sendAT(F("AT+CAGPS"), "OK", 1500);
}

static void transmitTelemetryCycle() {
  digitalWrite(PIN_LED, HIGH);

  FixData fix;
  readGNSS(fix);
  int rssi = readRSSI();
  int battery = readBatteryPercent();

  int n = snprintf_P(
    g_jsonBuf,
    sizeof(g_jsonBuf),
    PSTR("{\"deviceId\":\"%s\",\"secret\":\"%s\",\"timestamp\":0,"
         "\"latitude\":%s,\"longitude\":%s,\"speed\":%s,\"heading\":%s,"
         "\"battery\":%d,\"signal\":%d,\"has_fix\":%s}"),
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
    if (publishTelemetryMQTT(g_jsonBuf)) {
      g_pubFailCount = 0;
      g_lastPingMs = millis();
      DBG_PRINTLN(F("[MQTT] Telemetry delivered."));
    } else {
      g_pubFailCount++;
      DBG_PRINTLN(F("[MQTT] Publish failed."));
      if (g_pubFailCount >= 2) {
        closeTCP();
        g_state = STATE_OFFLINE_RECOVERY;
      }
    }
  }

  digitalWrite(PIN_LED, LOW);
}

// ============================================================
// 8. Setup & Main State Machine
// ============================================================

void setup() {
  pinMode(PIN_LED, OUTPUT);
  digitalWrite(PIN_LED, LOW);
  if (PIN_MODEM_PWR >= 0) {
    pinMode(PIN_MODEM_PWR, OUTPUT);
    digitalWrite(PIN_MODEM_PWR, LOW);
  }

#if HAS_DEBUG_SERIAL
  Serial.begin(115200);
  unsigned long waitStart = millis();
  while (!Serial && (millis() - waitStart < 2500));
  DBG_PRINTLN(F("=== SIMCOMTRACK Arduino Nano + SIM7670G ==="));
#endif

  ModemSerial.begin(MODEM_BAUD);
  delay(800);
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
      if (!syncModemBaud()) {
        pulseModemPower();
      } else if (queryHardwareIMEI()) {
        DBG_PRINT(F("[MODEM] Device ID: "));
        DBG_PRINTLN(g_deviceId);
        g_state = STATE_LTE_CONNECT;
      } else {
        delay(1000);
      }
      break;

    case STATE_LTE_CONNECT:
      if (initLTE()) {
        DBG_PRINTLN(F("[LTE] Registered."));
        g_state = STATE_GNSS_ENABLE;
      } else {
        delay(3000);
      }
      break;

    case STATE_GNSS_ENABLE:
      enableGNSS();
      g_state = STATE_MQTT_CONNECT;
      break;

    case STATE_MQTT_CONNECT:
      if (connectMQTT()) {
        subscribeCommandsMQTT();
        g_pubFailCount = 0;
        g_lastTelemetryMs = now - TELEMETRY_INTERVAL_MS;
        g_state = STATE_ACTIVE_TRACKING;
      } else {
        delay(5000);
      }
      break;

    case STATE_ACTIVE_TRACKING:
      if (!g_mqttConnected || !g_socketOpen) {
        g_state = STATE_OFFLINE_RECOVERY;
        break;
      }
      if (now - g_lastTelemetryMs >= TELEMETRY_INTERVAL_MS) {
        g_lastTelemetryMs = now;
        transmitTelemetryCycle();
      }
      break;

    case STATE_OFFLINE_RECOVERY:
      if (now - g_lastRetryMs >= 8000UL) {
        g_lastRetryMs = now;
        if (!sendAT(F("AT+CEREG?"), "OK", 1500) ||
            (strstr(g_rxBuf, ",1") == nullptr && strstr(g_rxBuf, ",5") == nullptr)) {
          g_state = STATE_LTE_CONNECT;
        } else if (connectMQTT()) {
          subscribeCommandsMQTT();
          g_pubFailCount = 0;
          g_state = STATE_ACTIVE_TRACKING;
        }
      }
      break;
  }

  delay(20);
}
