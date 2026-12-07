# Standalone SIM7670G Tracker: Arduino Nano & Arduino Micro

This folder turns an **Arduino Nano** (`ATmega328P`), **Arduino Nano Every**, or **Arduino Micro** (`ATmega32U4`) plus a **SIMCom SIM7670G** breakout board into a standalone LTE + GNSS tracker compatible with **SIMCOMTRACK** (`firmware/` ESP32 protocol).

---

## 1. Arduino Nano Wiring (Recommended: Hardware UART)

Wire your Arduino Nano directly to the SIM7670G breakout using a **5 V → 3.3 V resistor divider** on the Nano's `TX` line and a **5 V / 2–3 A power supply** for LTE transmit bursts:

```text
   ARDUINO NANO (5V)                      SIM7670G BREAKOUT (3.3V)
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
|  D4       ---------------------------> PWRKEY (optional boot pulse)  |
|                     |                |                               |
|  GND  -------+------------------------ GND  <--- 5V/2-3A PSU GND     |
|                     |                |                               |
|  5V   <------------------------------- 5V/VCC <--- 5V/2-3A PSU +5V   |
|                     |                |                               |
|  D13      ---------------------------> Built-in Status LED           |
+---------------------+                +-------------------------------+
```

### Key Rules for Arduino Nano
1. **Your Nano's `RX0` and `TX1` pins are `D0` and `D1`**: Connect `RX0` ← `TXD` and `TX1` → voltage divider → `RXD`. **Unplug `RX0` and `TX1` while uploading** code from Arduino IDE (they share the USB-to-UART chip), then plug them back in after upload finishes.
2. **Never rely on Arduino's `3.3V` pin** to power the SIM7670G—LTE registration pulls up to **2 A spikes**. Power both from a 5 V / 2–3 A supply (or USB power bank rated ≥ 2 A) with shared `GND`.
3. **Optional `SoftwareSerial` mode**: Set `#define USE_HARDWARE_SERIAL 0` in [`arduino_tracker.ino`](./arduino_tracker.ino) to wire `D8` (RX) and `D7` (TX) at `19200` baud instead—this leaves USB `Serial` free for Arduino IDE Serial Monitor debugging. On boot, the sketch automatically probes `115200` and switches the modem to `19200` (`AT+IPR=19200`).

---

## 2. How It Matches the ESP32 & PC Implementations

- **Zero-Heap Buffers (`< 2 KB` SRAM safe)**: No `String` allocations in `loop()`; uses fixed `char[]`/`uint8_t[]` buffers with `PROGMEM` format strings.
- **Full LTE & PDP Setup**: Runs `ATE0`, `AT+CMEE=2`, `AT+CPIN?`, `AT+CGDCONT=1,"IP",CELLULAR_APN`, `AT+CGATT=1`, `AT+CGACT=1,1`, `AT+CEREG?`, and `AT+NETOPEN` (ported from `firmware/src/sim7670_driver.cpp`).
- **ESP32-Identical TCP MQTT 3.1.1 Transport**: Uses `AT+CIPOPEN=0,"TCP",...` + `AT+CIPSEND=0,...` with binary MQTT 3.1.1 `CONNECT`, `SUBSCRIBE` (`trackers/<deviceId>/commands`), `PUBLISH` QoS 0 (`trackers/<deviceId>/telemetry`), and `PINGREQ` keepalives.
- **Dual GNSS Parser + Precision Fix**: Enables `AT+CGNSSPWR=1` / `AT+CGNSPWR=1`, `AT+CGNSSMODE=15`, and `AT+CAGPS`, parses **both** 5-constellation decimal degrees and 4-constellation `DDMM.MMMMMM` formats (`AT+CGNSSINFO` + `AT+CGNSINF` fallback), and uses integer microdegree math so coordinates keep full 6-decimal precision on 8-bit AVR.

---

## 3. Configure & Flash

1. Enroll the tracker in SIMCOMTRACK Admin using its 15-digit IMEI (`AT+CGSN`, or your custom `DEVICE_UUID_OVERRIDE`), and copy the generated **device secret**.
2. Open [`arduino_tracker.ino`](./arduino_tracker.ino) in Arduino IDE and edit the configuration block:
   - `CELLULAR_APN` — your SIM carrier APN (e.g., `"safaricom"`, `"internet"`)
   - `MQTT_BROKER_HOST` & `MQTT_BROKER_PORT` — matches ESP32 (`"20.74.242.202"`, `2354`)
   - `TRACKER_DEVICE_SECRET` — paste your 32+ character enrolled device secret
3. **Unplug `D0` and `D1`** (if `USE_HARDWARE_SERIAL == 1`).
4. Select **Tools → Board → Arduino Nano** (try **Processor: ATmega328P (Old Bootloader)** if upload fails on a clone board).
5. Click **Upload**, reconnect `D0` and `D1`, and power via your 5 V / 2–3 A supply. `D13` blinks each time telemetry is delivered.
