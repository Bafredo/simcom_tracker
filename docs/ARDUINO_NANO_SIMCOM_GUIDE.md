# Getting a SIMCom Module Working with an Arduino Nano

This guide walks through wiring, powering, testing, and flashing an **Arduino Nano** with a **SIMCom cellular/GNSS module** (such as **SIM7670G**, **SIM7600**, **A7670**, or **SIM800/SIM7000**) for the **SIMCOMTRACK** platform.

It builds on the existing Arduino sketch in [`arduino_tracker/arduino_tracker.ino`](../arduino_tracker/arduino_tracker.ino) and [`arduino_tracker/README.md`](../arduino_tracker/README.md).

---

## 1. Before You Start: Check 3 Critical Hardware Rules

Most Arduino + SIMCom failures come from power, voltage levels, or baud rate mismatches—not code.

1. **Power Supply (2 A Peak Current)**:
   - Do **not** power a SIMCom module from the Arduino Nano's onboard `3.3V` pin or a weak PC USB port alone during LTE/GSM transmission.
   - SIMCom modems draw **up to 2 A spikes** during network registration and data upload, which causes brownouts (the module resets continuously or drops off the network).
   - Use an external **5 V, 2–3 A** power supply (or a 3.7–4.2 V LiPo battery on `VBAT` if using a bare module) and **connect all grounds (`GND`) together**.
   - Place a **470 µF–1000 µF electrolytic capacitor** across the modem's `VCC`/`GND` if you see random resets on transmit.

2. **Logic Voltage Level Shifting (5 V → 3.3 V)**:
   - Classic **Arduino Nano (ATmega328P)** and **Nano Every** use **5 V UART logic**.
   - Most SIMCom breakout boards use **3.3 V UART logic** (bare chips without a level-shifting breakout use **1.8 V**—check your board's datasheet/silkscreen before wiring!).
   - **Modem `TX` → Nano `RX`**: Direct connection is usually fine for 3.3 V modems (the Nano reads ≥ 3.0 V as `HIGH`).
   - **Nano `TX` → Modem `RX`**: **Must** be stepped down from 5 V to 3.3 V using a resistor divider (**1 kΩ** series + **2 kΩ** to `GND`) or a bidirectional logic level converter.

3. **Arduino Nano UART Selection**:
   - **Classic Arduino Nano (ATmega328P)** has only **one** hardware UART (`Serial` on pins `D0` RX and `D1` TX), shared with the USB chip.
   - **Arduino Nano Every (ATmega4809)** has a dedicated `Serial1` on `D0`/`D1`, separate from USB `Serial`.

| Mode | Pins on Nano | Max Reliable Baud | Pros | Cons |
| :--- | :--- | :--- | :--- | :--- |
| **Option A: Hardware UART** (`Serial`) | `D0` (RX), `D1` (TX) | `115200` | Rock-solid at default modem baud rate | Must unplug `D0`/`D1` while uploading sketches; no USB Serial Monitor debug output while running |
| **Option B: `SoftwareSerial`** | `D8` (RX), `D7` (TX) | `9600` or `19200` | Upload anytime; USB `Serial` remains free for Serial Monitor debugging | Unreliable at `115200` baud; requires lowering the SIMCom baud rate first (`AT+IPR=19200`) |

---

## 2. Wiring Diagrams (Classic Arduino Nano, 3.3 V Breakout)

### Option A — Hardware UART (`RX0` / `TX1`, Recommended for Deployment)

*(On the Arduino Nano PCB silkscreen, Pin `D0` is labeled **`RX0`** and Pin `D1` is labeled **`TX1`**.)*

```text
   ARDUINO NANO (5V)                      SIMCOM BREAKOUT (3.3V UART)
+---------------------+                +-------------------------------+
|                     |                |                               |
|  RX0 (D0) <--------------------------- TXD                           |
|                     |                |                               |
|  TX1 (D1) ---+      |                |                               |
|              |      |                |                               |
|            [1kΩ]    |                |                               |
|              |      |                |                               |
|              +-----------------------> RXD (3.3V safe)               |
|              |      |                |                               |
|            [2kΩ]    |                |                               |
|              |      |                |                               |
|  D4       ---------------------------> PWRKEY (optional)             |
|                     |                |                               |
|  GND  -------+------------------------ GND  <--- 5V/2-3A PSU GND     |
|                     |                |                               |
|  5V   <------------------------------- VCC/5V <--- 5V/2-3A PSU +5V   |
|                     |                |                               |
|  D13  -----------------> Built-in Status LED                         |
+---------------------+                +-------------------------------+
```

> **Upload note**: With Option A, temporarily disconnect **`RX0`** and **`TX1`** before clicking **Upload** in Arduino IDE, then reconnect them after flashing completes.

### Option B — `SoftwareSerial` (`D8` / `D7`, Recommended for Bench Testing)

Wire exactly as above, except:
- **Nano `D8` (RX)** ← **SIMCom `TXD`**
- **Nano `D7` (TX)** → **1 kΩ / 2 kΩ divider** → **SIMCom `RXD`**
- Keep `D0` / `D1` disconnected so USB Serial Monitor works over `115200` baud.

> **Important**: Check whether your breakout board has a **`PWRKEY`** pin that needs a pulse to boot. Many USB/dev breakouts auto-boot on power, while some require pulling `PWRKEY` LOW for ~1.5 seconds (or pressing the physical `PWR` button on the board) until the `NET`/`STATUS` LED turns on.

---

## 3. Step 1 — Bench-Test the Modem via AT Pass-Through

Before running full GPS/telemetry firmware, verify UART communication, SIM detection, and signal strength with a tiny pass-through sketch (using `SoftwareSerial` on `D8`/`D7`).

1. If your modem defaults to `115200` baud and you are using `SoftwareSerial`, set the modem to `19200` baud once (either via USB-TTL adapter or briefly connecting at `115200` to send `AT+IPR=19200`, followed by `AT&W`):

```cpp
#include <SoftwareSerial.h>

SoftwareSerial sim(8, 7); // Nano RX = D8, TX = D7

void setup() {
  Serial.begin(115200);   // PC Serial Monitor (set Both NL & CR)
  sim.begin(19200);       // Change to 9600 if your module uses 9600
  Serial.println(F("SIMCom AT bridge ready. Type AT commands:"));
}

void loop() {
  if (sim.available()) Serial.write(sim.read());
  if (Serial.available()) sim.write(Serial.read());
}
```

2. Open **Tools → Serial Monitor**, set line ending to **Both NL & CR** and baud to **115200**, then run these commands in order:

| Command | Expected Response | What It Verifies |
| :--- | :--- | :--- |
| `AT` | `OK` | UART wiring and baud rate are working |
| `ATE0` | `OK` | Disables command echo (cleaner parsing) |
| `AT+CGSN` | 15-digit IMEI + `OK` | Hardware identifier (save this for enrollment) |
| `AT+CPIN?` | `+CPIN: READY` | SIM card is inserted, unlocked, and detected |
| `AT+CSQ` | `+CSQ: <rssi>,0` (e.g., `15`–`31`, not `99`) | Cellular antenna & RF signal (`99` = no signal) |
| `AT+CEREG?` *(LTE)* / `AT+CREG?` *(2G)* | `+CEREG: 0,1` or `0,5` | Registered on home (`1`) or roaming (`5`) network |
| `AT+CGDCONT=1,"IP","<your_apn>"` | `OK` | Sets your carrier's cellular APN |

---

## 4. Step 2 — Enroll the Device in SIMCOMTRACK

The backend rejects telemetry unless the device exists and sends its provisioned `secret`.

1. Sign in to the **SIMCOMTRACK Web Admin** (`https://track.rupra.co.ke`) or mobile admin view.
2. Click **Enroll device** and enter:
   - **Hardware UUID / IMEI**: the 15-digit IMEI from `AT+CGSN` (e.g., `864643060402460`).
   - **Device name**, **Model**, and **Asset tag** (optional).
3. Copy and store the returned **`secret`** (and **`pairingCode`** if an end user will claim it).

---

## 5. Step 3 — Send Telemetry to SIMCOMTRACK

The SIMCOMTRACK backend accepts telemetry via **two transports** (`backend/internal/handlers/telemetry.go` and `backend/internal/models/models.go`):

- **Option 1 (Recommended over Public Internet): HTTPS `POST`** to `https://track.rupra.co.ke/api/v1/telemetry/ingest`
- **Option 2 (Dedicated / VPN / Dev Network): MQTT** on topic `trackers/<deviceId>/telemetry`

### JSON Payload Schema

```json
{
  "deviceId": "864643060402460",
  "secret": "<YOUR_PROVISIONED_SECRET>",
  "latitude": -1.286389,
  "longitude": 36.817223,
  "speed": 12.4,
  "heading": 90.0,
  "battery": 85,
  "signal": -70,
  "has_fix": true,
  "timestamp": 0
}
```

> Notes from `backend/internal/models/models.go`:
> - `timestamp: 0` tells the backend to stamp the fix with server receive time if your Nano has no RTC synced.
> - Set `"has_fix": false` when sending heartbeat telemetry (battery/signal) before GPS acquires a lock so `0, 0` coordinates are not plotted as a real location.

---

### Option 1: Using HTTPS (`POST /api/v1/telemetry/ingest`) on SIM7670G / SIM7600

Using the modem's built-in AT HTTP/TLS stack avoids raw MQTT port exposure and works over standard port `443` without heavy Arduino TLS libraries (crucial because the Nano only has 2 KB of SRAM).

Core AT sequence for **SIM7670G / SIM7600**:

```text
AT+CGNSSPWR=1                                 // Power on GNSS (SIM7670G; use AT+CGPS=1 on SIM7600)
AT+CGNSSINFO                                  // Read GPS fix (or AT+CGPSINFO on SIM7600)

AT+HTTPINIT
AT+HTTPPARA="URL","https://track.rupra.co.ke/api/v1/telemetry/ingest"
AT+HTTPPARA="CONTENT","application/json"
AT+HTTPDATA=<byte_length>,10000               // Wait for DOWNLOAD prompt, then send JSON body
AT+HTTPACTION=1                               // Execute POST -> wait for +HTTPACTION: 1,200,<len>
AT+HTTPTERM
```

- `200` response (`{"status":"ACCEPTED"}`): Telemetry saved and broadcast over WebSocket.
- `401`: `secret` does not match the enrolled device.
- `404`: `deviceId` has not been enrolled yet.
- `422`: Invalid JSON or out-of-range coordinates.

---

### Option 2: Using the Existing Repo Sketch (`arduino_tracker/arduino_tracker.ino`)

The repository includes a Nano-hardened sketch at [`arduino_tracker/arduino_tracker.ino`](../arduino_tracker/arduino_tracker.ino) aligned with the tested **ESP32 (`firmware/`)** and **PC (`module_app/`)** implementations:
- Uses fixed static `char`/`uint8_t` buffers (zero `String` heap fragmentation in `loop()`).
- Runs full LTE PDP activation (`AT+CGDCONT`, `AT+CGATT=1`, `AT+CGACT=1,1`, `AT+NETOPEN`) and pulses `D4` (`PWRKEY`) if the modem doesn't respond.
- Connects over **raw TCP binary MQTT 3.1.1** (`AT+CIPOPEN` + `AT+CIPSEND`) to `MQTT_BROKER_HOST:MQTT_BROKER_PORT` (`20.74.242.202:2354`, matching `firmware/include/config.h`).
- Parses **both** `AT+CGNSSINFO` (4- & 5-constellation) and `AT+CGNSINF` using integer microdegree math so all 6 decimal digits are preserved on 8-bit AVR.

Before flashing [`arduino_tracker/arduino_tracker.ino`](../arduino_tracker/arduino_tracker.ino) to an **Arduino Nano**:

1. **Choose UART wiring** (line `68`):
   - `USE_HARDWARE_SERIAL 1` → Pins `D0`/`D1` at `115200` baud (recommended; disconnect `D0`/`D1` while flashing).
   - `USE_HARDWARE_SERIAL 0` → `SoftwareSerial` on `D8`/`D7` at `19200` baud (auto-probes `115200` and runs `AT+IPR=19200` on startup).
2. **Set APN, Broker, and Secret** (lines `41–53`):
   - Update `CELLULAR_APN` to match your cellular SIM carrier (e.g., `"safaricom"`, `"internet"`).
   - Verify `MQTT_BROKER_HOST` (`"20.74.242.202"`) and `MQTT_BROKER_PORT` (`2354`).
   - Set `TRACKER_DEVICE_SECRET` to your enrolled device's 32+ character secret.
3. **Flash in Arduino IDE**:
   - **Tools → Board**: **Arduino Nano**
   - **Tools → Processor**: **ATmega328P** (try **ATmega328P (Old Bootloader)** if upload fails on clone Nanos)
   - **Tools → Port**: select your USB serial port
   - Disconnect `D0`/`D1` (if using Option A), click **Upload**, then reconnect `D0`/`D1`.

---

## 6. Troubleshooting

| Symptom | Likely Cause | Fix |
| :--- | :--- | :--- |
| No response to `AT` | Wrong baud rate, swapped `TX`/`RX`, or modem off | Swap `TX`/`RX`, test `9600` / `19200` / `115200`, pulse `PWRKEY` |
| Garbled characters (`⸮⸮⸮`) | `SoftwareSerial` running at `115200` baud | Switch to Hardware `Serial` (`D0`/`D1`) or set modem to `AT+IPR=19200` + `AT&W` |
| Modem LED blinks then turns off repeatedly | Brownout during RF burst | Power modem from a dedicated **5 V 2–3 A** supply with shared `GND` and bulk capacitor |
| `avrdude: stk500_recv(): programmer is not responding` | Modem wired to `D0`/`D1` during upload, or wrong bootloader | Unplug `D0`/`D1` before uploading; try **ATmega328P (Old Bootloader)** |
| `+CSQ: 99,99` or `+CEREG: 0,2` forever | Missing/loose cellular antenna, wrong SIM band, or PIN-locked SIM | Seat LTE antenna firmly, confirm SIM has active data plan and no PIN lock |
| `+CGNSSINFO` returns empty fields (`,,,,`) | Indoors / no sky view / passive vs active GNSS antenna | Place GNSS antenna near a window or outdoors (cold start takes 30–90 s) |
| HTTP `401` / MQTT disconnects immediately | Wrong `secret` or unprovisioned device | Re-check `deviceId` (IMEI) and `secret` from enrollment |
