# SIM7670G-MNGV (Qualcomm QCX216) Module Application Exploration

This directory contains the architecture, exploration findings, and application templates for running code directly on/with the connected **SIMCom SIM7670G-MNGV** LTE Cat.1bis module.

---

## 1. Connected Hardware Exploration & Diagnosis

During real-time hardware probing of the connected device, the following details were identified:

| Parameter | Probed Value | Note |
|---|---|---|
| **Module Model** | `SIM7670G-MNGV` | Global LTE Cat 1bis module with integrated GNSS |
| **SoC / Chipset** | **Qualcomm QCX216** | Ultra-low power LTE Cat.1bis SoC (`+CGMM:"qualcomm","QCX216"`) |
| **Firmware Revision** | `2374B05SIM767XM5A_M` | Build: `SIM767XM5_B05V01_241206` (Dec 2024) |
| **USB Identity** | `05c6:9330` | Qualcomm Composite Device |
| **Active SIM Status** | `+CPIN: READY` | Registered on LTE (Band 41, PLMN `639-03`) |
| **Signal Quality** | `CSQ 28,0` | Excellent LTE signal (~ -57 dBm) |
| **Cellular PDP IP** | `10.246.172.19` | Active data bearer via APN `"internet"` |
| **Flash Filesystem** | `C:/` | 288 KB flash partition available (`+FSMEM`) |

### USB Endpoints and Interface Mapping

When plugged into Linux via USB, the module presents:
- **`enx2289846a96ab`**: RNDIS High-Speed Cellular Network Interface
- **`/dev/ttyACM0`**: Primary AT Command Port (Full V.25ter command processor)
- **`/dev/ttyACM1`**: Diagnostic / Modem Trace Log Port
- **`/dev/ttyACM2`**: Secondary AT / PPP Data Port
- **`/dev/ttyACM3`**: COM Port

---

## 2. Running Applications on the Module: Two Architecture Approaches

There are two primary ways to run an application with this module:

### Approach A: OpenCPU / On-Chip Embedded App (Autonomous Module)
- **Concept**: The application code is compiled into ARM machine code and flashed directly into the module's flash memory. The Qualcomm QCX216's internal ARM Cortex core runs your tracker logic directly—**eliminating the external ESP32-S3 microcontroller completely**.
- **Execution Environment**:
  - Qualcomm QCX216 runs an RTOS (ThreadX / FreeRTOS).
  - SIMCom provides the **SIM7670G OpenCPU C SDK**.
  - Your application runs as a FreeRTOS/ThreadX user task (`sapi_main` or `app_entry`).
  - Calls internal C APIs (`simcom_gnss_*`, `simcom_mqtt_*`, `simcom_gpio_*`) directly without AT string serialization.
- **Source Code**: Provided in [`src/main.c`](file:///home/fred/Desktop/personal/simcomtrack/module_app/src/main.c) and [`include/simcom_api.h`](file:///home/fred/Desktop/personal/simcomtrack/module_app/include/simcom_api.h).
- **Toolchain**: `arm-none-eabi-gcc` or Qualcomm ARM Compiler.

### Approach B: Host-Side User-Space Daemon (Laptop / SBC / Pi)
- **Concept**: If the SIM7670G is connected to a Linux host (e.g., this laptop, a Raspberry Pi, or an automotive telematics box), a user-space daemon runs on the host OS.
- **Communication**:
  - Talks to `/dev/ttyACM0` for GPS NMEA sentences (`AT+CGNSSINFO`) and hardware control.
  - Or uses the RNDIS network interface (`enx2289846a96ab`) for standard TCP/MQTT/HTTPS traffic directly over LTE.
- **Source Code**: Provided in [`scripts/daemon.py`](file:///home/fred/Desktop/personal/simcomtrack/module_app/scripts/daemon.py) and [`scripts/probe_module.py`](file:///home/fred/Desktop/personal/simcomtrack/module_app/scripts/probe_module.py).

---

## 3. Directory Layout

```
module_app/
├── README.md                      # This architecture & exploration document
├── Makefile                       # Cross-compilation Makefile for ARM Cortex-M
├── include/
│   ├── app_config.h               # Tracker device configuration (UUID, MQTT broker, intervals)
│   └── simcom_api.h               # OpenCPU C SDK API declarations & RTOS bindings
├── src/
│   └── main.c                     # Standalone OpenCPU application source (GPS + MQTT + Relay)
└── scripts/
    ├── probe_module.py            # Live diagnostic utility to query module status
    └── daemon.py                  # Linux user-space tracker service interacting with the module
```

---

## 4. How to Use the Exploration Scripts

### Probing the Module Live:
```bash
python3 scripts/probe_module.py
```
This queries the module over `/dev/ttyACM0` for cellular signal, GNSS engine state, IMEI, SIM status, and IP address.

### Running the Host-Side Daemon:
```bash
python3 scripts/daemon.py --port /dev/ttyACM0 --broker 127.0.0.1 --device FRD-1001
```
This reads GPS fixes from the SIM7670G, formats JSON telemetry, and pushes it directly into the SimComTrack backend.
