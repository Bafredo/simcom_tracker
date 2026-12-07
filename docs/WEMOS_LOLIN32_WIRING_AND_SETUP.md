# Wemos LOLIN32 Lite + SIMCom (SIM7670G) Wiring & Setup Guide

This guide covers hardware wiring, power architecture, AT bench testing, device enrollment, and flashing for a **Wemos LOLIN32 Lite (ESP32)** paired with a **SIMCom LTE/GNSS module** (such as **SIM7670G**, **SIM7600**, or **A7670**) for the **SIMCOMTRACK** platform.

It documents the exact firmware implementation in [`lolin32_tracker/lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino), [`lolin32_tracker/platformio.ini`](../lolin32_tracker/platformio.ini), and [`lolin32_tracker/README.md`](../lolin32_tracker/README.md).

---

## 1. Critical Hardware Rules Before Wiring

1. **Power Architecture (LOLIN32 Lite Has No `5V` Pin)**:
   - Unlike an ESP32 DevKit or Arduino Nano, the **Wemos LOLIN32 Lite does not expose a `5V` / `VIN` pin**. Its exposed power pins are `3V` (3.3 V regulator output), `GND`, and a 2-pin **JST-PH 2.0 mm LiPo** battery socket with an onboard TP4054 charger.
   - Never power a SIM7670G / SIM7600 modem from the LOLIN32 Lite's `3V` pin. Cellular TX bursts pull **up to 2 A peak**, which collapses the 3.3 V rail and resets both boards continuously.
   - Power the SIMCom breakout from a dedicated **5 V, 2–3 A** DC supply (or regulated buck converter / 3.7–4.2 V high-drain LiPo directly to `VBAT` if supported by your module).
   - Add a **470 µF–1000 µF electrolytic capacitor** across the modem's `VCC`/`GND` close to the module if you observe brownouts during LTE attach.
   - Tie **all `GND` lines together** (LOLIN32 Lite `GND`, SIMCom `GND`, and PSU `GND`).

2. **Native 3.3 V UART Logic (No Voltage Divider Required)**:
   - The ESP32 on the Wemos LOLIN32 Lite runs natively at **3.3 V GPIO logic**.
   - Standard **3.3 V SIMCom breakout boards** connect directly between LOLIN32 `GPIO 16/17` and modem `TXD/RXD` without resistors or level shifters.
   - **Check bare modules first**: If you are wiring a bare SIMCom module without a breakout board, its UART I/O may be **1.8 V**—wiring 3.3 V directly to a 1.8 V pin can damage the modem; use a 1.8 V ↔ 3.3 V level shifter in that case.

3. **Hardware UART (`Serial2`) Advantage**:
   - [`lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino) maps `ModemSerial` to **`Serial2`** on **`GPIO 16` (RX)** and **`GPIO 17` (TX)** at `115200` baud.
   - Because USB `Serial` stays completely separate, you can **leave the modem wired while flashing firmware** and still read full live logs over Serial Monitor.
   - *Board variant note*: `GPIO 16` and `GPIO 17` are free on **Wemos LOLIN32 Lite** and standard **LOLIN32** (non-PSRAM). If you substitute an ESP32-WROVER board with PSRAM (such as *LOLIN32 Pro*), reassign `PIN_MODEM_RX` and `PIN_MODEM_TX` away from `16`/`17`.

---

## 2. Pinout & Wiring Diagram

### Core Pin Mapping (`lolin32_tracker.ino`)

| LOLIN32 Lite Pin | Firmware Macro | Direction | SIM7670G / Connection | Notes |
| :--- | :--- | :--- | :--- | :--- |
| **`GPIO 16`** | `PIN_MODEM_RX` | Input (`RX2`) | Modem **`TXD`** | `115200` baud, 8N1 |
| **`GPIO 17`** | `PIN_MODEM_TX` | Output (`TX2`) | Modem **`RXD`** | Direct 3.3 V (no divider needed for 3.3 V breakouts) |
| **`GPIO 4`** | `PIN_MODEM_PWR` | Output | Modem **`PWRKEY`** *(optional)* | Pulses `HIGH` for `1500 ms` on init failure; set `-1` if unused |
| **`GPIO 22`** | `PIN_LED` | Output | Onboard blue LED | Built-in (`LOW` = ON); blinks on telemetry publish |
| **`GPIO 35`** *(opt.)* | `PIN_BATTERY_ADC` | Analog Input | 1:1 divider midpoint (`VBAT`) | Disabled by default (`-1` reports `100%`) |
| **`GND`** | — | Ground | Modem **`GND`** + PSU **`GND`** | Must be shared across all devices |

### ASCII Wiring Schematic

```text
  WEMOS LOLIN32 LITE (3.3V)               SIM7670G BREAKOUT (3.3V UART)
+----------------------------+          +---------------------------------+
|                            |          |                                 |
|  GPIO 16 (RX2) <----------------------- TXD                             |
|  GPIO 17 (TX2) -----------------------> RXD   (3.3V direct, no divider) |
|  GPIO 4        -----------------------> PWRKEY (optional boot pulse)    |
|  GPIO 22       ---> Onboard Blue LED  |                                 |
|                            |          |                                 |
|  GND  ----------+---------------------- GND  <--- 5V / 2-3A PSU (-)     |
|                 |          |          |                                 |
|  (Micro-USB or  |          |          |  VCC / 5V <--- 5V / 2-3A PSU (+)|
|   3.7V LiPo JST)|          |          |                 (+ 470uF-1000uF |
|                 |          |          |                  cap to GND)    |
+-----------------|----------+          +---------------------------------+
                  |
  Optional Battery Divider (if tracking LiPo % with PIN_BATTERY_ADC = 35):
  LiPo (+) ---> [100 kΩ] ---> GPIO 35 ---> [100 kΩ] ---> GND
```

> **PWRKEY polarity note**: In [`lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino#L136-L143), `pulseModemPower()` drives `GPIO 4` **`HIGH` for 1.5 s**, then `LOW`. Most SIM7670G breakouts include an NPN transistor on `PWRKEY` so a `HIGH` GPIO pulse pulls the chip's internal PWRKEY line to ground. If your breakout wires `PWRKEY` directly without a transistor (active-LOW), invert `HIGH`/`LOW` in `pulseModemPower()` or set `#define PIN_MODEM_PWR -1` if your breakout auto-boots on power.

> **Battery ADC note**: `GPIO 35` is an input-only ADC pin with a `0–3.3 V` ceiling. Using two equal `100 kΩ` resistors divides a `4.2 V` LiPo down to `2.1 V` (`pinV * 2.0f` in [`readBatteryPercent()`](../lolin32_tracker/lolin32_tracker.ino#L310-L317)). Change `#define PIN_BATTERY_ADC -1` to `35` when wired.

---

## 3. Step 1 — Bench-Test the Modem via AT Pass-Through

Before flashing the full tracker firmware, verify UART wiring, SIM card status, cellular registration, and GNSS lock using an ESP32 `Serial2` bridge sketch.

1. Upload this minimal pass-through sketch to the LOLIN32 Lite:

```cpp
#include <Arduino.h>

void setup() {
  Serial.begin(115200);
  Serial2.begin(115200, SERIAL_8N1, 16, 17); // RX = GPIO 16, TX = GPIO 17
  delay(500);
  Serial.println("LOLIN32 <-> SIM7670G AT bridge ready:");
}

void loop() {
  if (Serial2.available()) Serial.write(Serial2.read());
  if (Serial.available()) Serial2.write(Serial.read());
}
```

2. Open Serial Monitor at **115200 baud** with **Both NL & CR** line endings, then test these commands:

| Command | Expected Output | What It Confirms |
| :--- | :--- | :--- |
| `AT` | `OK` | Wiring and `115200` baud link are working |
| `ATE0` | `OK` | Echo disabled for clean parsing |
| `AT+CGSN` | `864643060402460` + `OK` | Hardware IMEI (save for device enrollment) |
| `AT+CPIN?` | `+CPIN: READY` | SIM card detected and PIN-unlocked |
| `AT+CSQ` | `+CSQ: 18,0` *(anything `10–31`, not `99`)* | LTE antenna connected and signal present |
| `AT+CEREG?` | `+CEREG: 0,1` or `+CEREG: 0,5` | Registered on home (`1`) or roaming (`5`) LTE network |
| `AT+CGNSSPWR=1` | `OK` | GNSS engine powered on *(place GPS antenna outdoors/window)* |
| `AT+CGNSSINFO` | Lat/Lon/Speed/Heading fields | GNSS coordinates acquiring/locked |

---

## 4. Step 2 — Enroll the Tracker in SIMCOMTRACK

The backend rejects MQTT or HTTP telemetry for unknown devices or mismatched secrets.

1. Sign in to the **SIMCOMTRACK Web Console** (`https://track.rupra.co.ke`) or mobile admin view as an administrator.
2. Open **Enroll Device** and fill in:
   - **Device UUID / Hardware ID**: Either your modem's 15-digit IMEI from `AT+CGSN` (recommended when keeping `DEVICE_UUID_OVERRIDE ""`) or a custom ID like `FRD-1001`.
   - **Device Name**, **Model**, and **Asset Tag** (optional).
3. Save the generated **32+ character `secret`** immediately (and share the pairing code if assigning to an end user).

---

## 5. Step 3 — Configure Firmware Parameters

Open [`lolin32_tracker/lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino#L27-L56) and set Section 1 & Section 2 values:

```cpp
// Cellular APN for your SIM card (e.g., "safaricom", "internet", "airtelgprs")
#define CELLULAR_APN          "internet"

// MQTT broker host & port (verify against your live SIMCOMTRACK server)
#define MQTT_BROKER_HOST      "rupra.co.ke"   // or server IP; default in repo is "20.74.242.202"
#define MQTT_BROKER_PORT      1883            // or your exposed MQTT broker port (default in .ino: 2354)

// Empty "" auto-reads hardware IMEI via AT+CGSN; or set explicit ID e.g. "FRD-1001"
#define DEVICE_UUID_OVERRIDE  ""

// REQUIRED: Paste the 32+ character telemetry secret returned by enrollment
#define TRACKER_DEVICE_SECRET "<PASTE_32_PLUS_CHAR_SECRET_HERE>"

// Reporting interval (keep <= 30000 ms for 60s MQTT keepalive)
#define TELEMETRY_INTERVAL_MS 5000UL
```

> **Important broker host/port check**:
> - [`lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino#L31-L32) ships with `MQTT_BROKER_HOST "20.74.242.202"` and `MQTT_BROKER_PORT 2354` (matching [`firmware/include/config.h`](../firmware/include/config.h#L47-L48)).
> - Before deploying to production, verify the reachable MQTT TCP host/port on your backend server (`MQTT_BIND_ADDR`—typically port `1883` on `rupra.co.ke` if firewall-opened, or your tunnel/VPS IP).
> - If your SIM carrier or hosting firewall blocks outbound raw TCP on the MQTT port, switch telemetry delivery to HTTPS `POST https://track.rupra.co.ke/api/v1/telemetry/ingest` using the modem's `AT+HTTPINIT` / `AT+HTTPACTION=1` stack (see [`ARDUINO_NANO_SIMCOM_GUIDE.md`](./ARDUINO_NANO_SIMCOM_GUIDE.md#option-1-using-https-post-apiv1telemetryingest-on-sim7670g--sim7600)).

---

## 6. Step 4 — Build & Flash the Firmware

You can flash using either **PlatformIO** (recommended) or **Arduino IDE**.

### Option A — PlatformIO CLI (Recommended)

[`lolin32_tracker/platformio.ini`](../lolin32_tracker/platformio.ini) is already pre-configured with `board = lolin32_lite` and `monitor_speed = 115200`.

```bash
cd lolin32_tracker
pio run -t upload
pio device monitor
```

Or compile & flash with your secret injected via build flags without hardcoding it into the `.ino` file:

```bash
cd lolin32_tracker
PLATFORMIO_BUILD_FLAGS='-DTRACKER_DEVICE_SECRET="your_32_char_secret_here"' pio run -t upload && pio device monitor
```

### Option B — Arduino IDE

1. Open **File → Preferences** and add the ESP32 Board Manager URL if not already installed:
   `https://espressif.github.io/arduino-esp32/package_esp32_index.json`
2. Install **esp32 by Espressif Systems** in **Tools → Board → Boards Manager**.
3. Open [`lolin32_tracker/lolin32_tracker.ino`](../lolin32_tracker/lolin32_tracker.ino).
4. Configure board settings:
   - **Tools → Board**: **WEMOS LOLIN32** *(or **LOLIN32 Lite** / **LOLIN D32** if listed in your core version)*
   - **Tools → Upload Speed**: **921600** *(lower to **115200** if upload drops)*
   - **Tools → Port**: `/dev/ttyUSB0` *(Linux)* or `COMx` *(Windows)*
5. Click **Upload** (you do **not** need to disconnect `GPIO 16` or `GPIO 17`).
6. Open **Tools → Serial Monitor** at **115200 baud**.

> **Linux serial port permission note**: If `/dev/ttyUSB0` fails with *Permission denied*, add your user to the `dialout` group (`sudo usermod -aG dialout $USER`) and log out/back in.

---

## 7. Verifying Live Operation

When wired, enrolled, and flashed correctly, the Serial Monitor shows the state machine progression:

```text
=== SIMCOMTRACK Wemos LOLIN32 Lite + SIM7670G ===
[MODEM] Device ID: 864643060402460
[LTE] Registered.
[GNSS] Enabled.
[MQTT] CONNACK OK
[TELEMETRY] fix=false lat=0.000000 lng=0.000000 rssi=-75
[MQTT] Telemetry delivered.
```

- While indoors or waiting for GNSS cold start (`30–90 s`), telemetry publishes with `"has_fix":false`, updating online status, signal (`rssi`), and battery without plotting `0, 0` on the map.
- Once satellites lock outdoors or near a window, `fix=true` begins streaming real coordinates every `5` seconds (`TELEMETRY_INTERVAL_MS`), blinking the onboard `GPIO 22` LED on each transmit.
- The tracker also subscribes to `trackers/<deviceId>/commands` automatically after `CONNACK OK`.

---

## 8. Troubleshooting

| Symptom | Likely Cause | Fix |
| :--- | :--- | :--- |
| Serial port missing (`COM` / `/dev/ttyUSB0`) | Missing CH340 USB driver or charge-only USB cable | Use a known data Micro-USB cable; install CH340 driver on Windows/macOS |
| `Failed to connect to ESP32: Timed out waiting for packet header` | Auto-reset timing issue on USB upload | Hold the **BOOT** button (`GPIO 0`) while clicking Upload, release once `Writing at 0x...` starts; lower upload speed to `115200` |
| `[MODEM] Pulsing PWRKEY...` repeats forever | Swapped `TX/RX`, modem unpowered, or inverted `PWRKEY` | Verify `GPIO 16 → TXD` and `GPIO 17 → RXD`, check 5 V PSU & common `GND`, or press physical `PWR` button on breakout |
| Modem resets right after `[LTE]` attach | Power brownout during RF transmission | Use a dedicated **5 V / 2–3 A** supply + `470–1000 µF` capacitor across modem `VCC`/`GND` |
| `[ERR] Set TRACKER_DEVICE_SECRET (>=32 chars) before connecting.` | Empty or short `TRACKER_DEVICE_SECRET` | Paste full 32+ char secret from device enrollment into `lolin32_tracker.ino` |
| `[MQTT] TCP open failed.` or timeout | Wrong `MQTT_BROKER_HOST`/`PORT`, missing APN, or carrier firewall blocking port | Test AT+CGDCONT APN for your SIM; confirm broker TCP port reachability from public internet |
| `[MQTT] Broker rejected credentials.` | `deviceId` (IMEI or `DEVICE_UUID_OVERRIDE`) does not match enrolled `secret` | Verify `AT+CGSN` / `DEVICE_UUID_OVERRIDE` matches the enrolled UUID in SIMCOMTRACK and re-copy `secret` |
| `fix=false` indefinitely (`+CGNSSINFO` empty) | Indoor GPS attenuation or unplugged GNSS antenna | Connect active/passive GNSS antenna to the `GNSS` u.FL connector (not `MAIN`/`AUX` LTE) and move outdoors |
