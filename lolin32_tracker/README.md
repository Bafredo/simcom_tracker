# Standalone SIM7670G Tracker: Wemos LOLIN32 Lite (Backup Unit)

This sketch runs the exact same LTE/GNSS + MQTT 3.1.1 protocol as `arduino_tracker/` on a **Wemos LOLIN32 Lite** (ESP32), with native **3.3 V GPIO logic** and a dedicated hardware `Serial2` port so USB `Serial` stays free for Serial Monitor debugging.

---

## 1. Wiring Diagram

```text
  WEMOS LOLIN32 LITE (3.3V)              SIM7670G BREAKOUT
+---------------------------+          +-------------------------------+
|                           |          |                               |
|  GPIO 16 (RX2) <---------------------- TXD                           |
|  GPIO 17 (TX2) ----------------------> RXD  (3.3V direct, no divider)|
|  GPIO 4        ----------------------> PWRKEY (optional boot pulse)  |
|  GPIO 22       ---> Onboard LED (active LOW)                         |
|                           |          |                               |
|  GND           ----------------------- GND  <--- 5V/2-3A PSU GND     |
|                           |          |                               |
|  (USB or LiPo JST)        |          |  VCC/5V <--- 5V/2-3A PSU +5V  |
+---------------------------+          +-------------------------------+
```

> **Power note**: The Wemos LOLIN32 Lite does **not** have a regulated `5V` output pin (its JST connector is for a 3.7 V LiPo battery and the board runs on 3.3 V). Power the SIM7670G from your **5 V / 2–3 A** external supply and connect `GND` between the LOLIN32 Lite, SIM7670G, and 5 V supply.

---

## 2. How to Flash

### Option A: Arduino IDE
1. Edit `CELLULAR_APN` and `TRACKER_DEVICE_SECRET` at the top of [`lolin32_tracker.ino`](./lolin32_tracker.ino).
2. Select **Tools → Board → ESP32 Arduino → WEMOS LOLIN32** (or **LOLIN D32**).
3. Select the USB serial port and click **Upload** (no need to unplug GPIO 16/17).
4. Open Serial Monitor at **115200 baud** to watch live modem, GNSS, and MQTT status.

### Option B: PlatformIO
```bash
cd lolin32_tracker
pio run -t upload
```
