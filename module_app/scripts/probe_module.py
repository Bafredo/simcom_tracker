#!/usr/bin/env python3
"""
SIM7670G-MNGV Live Hardware Diagnostics & Probe Tool
Connects directly to the modem port (/dev/ttyACM0) and audits status.
"""

import sys
import time
import serial

DEFAULT_PORT = "/dev/ttyACM0"
BAUD_RATE = 115200

def send_at(ser, cmd, timeout=0.8):
    ser.reset_input_buffer()
    ser.write((cmd + "\r\n").encode("utf-8"))
    time.sleep(timeout)
    res = ser.read(8192).decode("utf-8", errors="replace").strip()
    return res

def main():
    port = sys.argv[1] if len(sys.argv) > 1 else DEFAULT_PORT
    print(f"\n========================================================")
    print(f" SIMCom SIM7670G Hardware Diagnostic Probe")
    print(f" Target Port: {port} @ {BAUD_RATE} baud")
    print(f"========================================================\n")

    try:
        ser = serial.Serial(port, BAUD_RATE, timeout=1)
    except Exception as e:
        print(f"[-] Failed to open {port}: {e}")
        print("    Ensure the module is plugged in and user is in the 'dialout' group.")
        sys.exit(1)

    # 1. Basic Identification
    print("[*] 1. Hardware & Chipset Identification:")
    ati = send_at(ser, "AT+SIMCOMATI")
    for line in ati.splitlines():
        if any(k in line for k in ["Model", "Revision", "IMEI", "Manufacturer"]):
            print(f"    • {line.strip()}")
    gmm = send_at(ser, "AT+GMM")
    print(f"    • Modem SoC: {gmm.replace('OK','').strip()}")

    # 2. SIM Card & Registration
    print("\n[*] 2. SIM Card & Cellular Status:")
    cpin = send_at(ser, "AT+CPIN?")
    print(f"    • SIM PIN State: {cpin.replace('OK','').strip()}")

    csq = send_at(ser, "AT+CSQ")
    print(f"    • Signal Quality (CSQ): {csq.replace('OK','').strip()}")

    cops = send_at(ser, "AT+COPS?")
    print(f"    • Network Operator: {cops.replace('OK','').strip()}")

    cereg = send_at(ser, "AT+CEREG?")
    print(f"    • LTE Registration: {cereg.replace('OK','').strip()}")

    cpsi = send_at(ser, "AT+CPSI?")
    print(f"    • Serving Cell Info: {cpsi.replace('OK','').strip()}")

    # 3. IP Data Bearer
    print("\n[*] 3. IP Data Bearer:")
    cgpaddr = send_at(ser, "AT+CGPADDR")
    print(f"    • Assigned IP Address: {cgpaddr.replace('OK','').strip()}")

    # 4. Storage & File System
    print("\n[*] 4. On-Chip Flash Storage:")
    fsmem = send_at(ser, "AT+FSMEM")
    print(f"    • Flash Free/Total: {fsmem.replace('OK','').strip()}")

    # 5. GNSS Engine Status
    print("\n[*] 5. GNSS / GPS Subsystem:")
    gnss_pwr = send_at(ser, "AT+CGNSSPWR?")
    was_on = "+CGNSSPWR: 1" in gnss_pwr
    print(f"    • GNSS Power State: {gnss_pwr.replace('OK','').strip()}")
    if not was_on:
        send_at(ser, "AT+CGNSSPWR=1", timeout=0.5)
    gnss_info = send_at(ser, "AT+CGNSSINFO")
    print(f"    • GNSS Satellites/Fix: {gnss_info.replace('OK','').strip()}")
    if not was_on:
        send_at(ser, "AT+CGNSSPWR=0", timeout=0.3)

    ser.close()
    print("\n[+] Diagnostic completed successfully.\n")

if __name__ == "__main__":
    main()
