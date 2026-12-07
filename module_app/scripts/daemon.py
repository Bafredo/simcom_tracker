#!/usr/bin/env python3
"""
SIM7670G User-Space Host Daemon
Runs on the host (Linux / Raspberry Pi / Telematics Box) talking to SIM7670G
via /dev/ttyACM0 to poll GPS fixes, read cellular metrics, and publish
real-time telemetry to the SimComTrack MQTT / HTTP backend.
"""

import sys
import time
import json
import os
import argparse
import serial

try:
    import paho.mqtt.client as mqtt
except ImportError:
    mqtt = None

DEFAULT_PORT = "/dev/ttyACM0"
DEFAULT_BAUD = 115200
DEFAULT_DEVICE_UUID = "AUTO"
DEFAULT_SECRET = ""
DEFAULT_MQTT_HOST = os.environ.get("TRACKER_MQTT_HOST", "localhost")
DEFAULT_MQTT_PORT = 2354

class Simcom7670Daemon:
    def __init__(self, port, baud, uuid, secret, mqtt_host, mqtt_port):
        self.port = port
        self.baud = baud
        self.uuid = uuid
        self.secret = (secret if secret != "AUTO" else "") or os.environ.get("TRACKER_DEVICE_SECRET", "")
        if len(self.secret)<32: raise ValueError("Provision TRACKER_DEVICE_SECRET with the enrollment telemetry key")
        self.mqtt_host = mqtt_host
        self.mqtt_port = mqtt_port
        self.ser = None
        self.mqtt_client = None
        self.relay_state = False

    def open_serial(self):
        print(f"[*] Opening serial interface on {self.port} @ {self.baud}...")
        self.ser = serial.Serial(self.port, self.baud, timeout=1)
        time.sleep(0.5)

    def send_at(self, cmd, wait=0.4):
        self.ser.reset_input_buffer()
        self.ser.write((cmd + "\r\n").encode("utf-8"))
        time.sleep(wait)
        res = self.ser.read(4096).decode("utf-8", errors="replace").strip()
        return res

    def init_modem(self):
        print("[*] Initializing SIM7670G modem & auto-start parameters...")
        self.send_at("ATE0") # Turn off echo
        self.send_at("AT+CFUN=1") # Full functionality

        # Query hardware IMEI as credential
        if self.uuid == "AUTO" or not self.uuid:
            cgsn = self.send_at("AT+CGSN")
            lines = [l.strip() for l in cgsn.splitlines() if l.strip().isdigit()]
            if lines:
                self.uuid = lines[0]
            else:
                raise RuntimeError("No modem identifier; provision --device explicitly")
            # Public IMEI is an identifier; never derive its secret from it.
            print(f"[+] Hardware identifier: {self.uuid}")
        
        # Power on GNSS
        print("[*] Powering on GNSS receiver (AT+CGNSSPWR=1)...")
        pwr_res = self.send_at("AT+CGNSSPWR=1", wait=0.5)
        print(f"    GNSS Power: {pwr_res}")

        # Check SIM and Signal
        cpin = self.send_at("AT+CPIN?")
        csq = self.send_at("AT+CSQ")
        print(f"    SIM: {cpin}")
        print(f"    Signal: {csq}")

    def parse_gnss_info(self, raw):
        """
        Parses +CGNSSINFO: [mode],[GPS_SVs],[GLONASS_SVs],[BEIDOU_SVs],[lat],[N/S],[lon],[E/W],[date],[UTC_time],[alt],[speed],[course],[PDOP],[HDOP],[VDOP]
        """
        if "+CGNSSINFO:" not in raw:
            return None
        
        try:
            line = raw.split("+CGNSSINFO:")[1].strip().split("\n")[0]
            parts = [p.strip() for p in line.split(",")]
            if len(parts) >= 8 and parts[4] and parts[6]:
                # Lat ddmm.mmmm
                raw_lat = float(parts[4])
                lat_deg = int(raw_lat / 100)
                lat_min = raw_lat - (lat_deg * 100)
                lat = lat_deg + (lat_min / 60.0)
                if parts[5] == 'S': lat = -lat

                # Lon dddmm.mmmm
                raw_lon = float(parts[6])
                lon_deg = int(raw_lon / 100)
                lon_min = raw_lon - (lon_deg * 100)
                lon = lon_deg + (lon_min / 60.0)
                if parts[7] == 'W': lon = -lon

                alt = float(parts[10]) if len(parts) > 10 and parts[10] else 0.0
                speed = float(parts[11]) if len(parts) > 11 and parts[11] else 0.0
                course = float(parts[12]) if len(parts) > 12 and parts[12] else 0.0

                return {
                    "has_fix": True,
                    "lat": round(lat, 6),
                    "lng": round(lon, 6),
                    "altitude": round(alt, 1),
                    "speed": round(speed, 1),
                    "heading": round(course, 1)
                }
        except Exception as e:
            print(f"[!] GNSS parsing error: {e}")

        return {"has_fix": False, "lat": 0.0, "lng": 0.0, "altitude": 0.0, "speed": 0.0, "heading": 0.0}

    def get_csq(self):
        res = self.send_at("AT+CSQ")
        try:
            if "+CSQ:" in res:
                return int(res.split("+CSQ:")[1].split(",")[0].strip())
        except Exception:
            pass
        return 99

    def connect_mqtt(self):
        if not mqtt:
            raise RuntimeError("Install paho-mqtt before starting telemetry")

        def on_connect(client, userdata, flags, rc):
            if rc != 0:
                print("[!] MQTT authentication rejected")
                return
            print("[+] Authenticated telemetry connection established")
            # No command capability: this daemon has no verified relay adapter.

        self.mqtt_client = mqtt.Client(client_id=f"daemon_{self.uuid}")
        self.mqtt_client.on_connect = on_connect
        try:
            self.mqtt_client.username_pw_set(self.uuid,self.secret)
            self.mqtt_client.max_queued_messages_set(128)
            self.mqtt_client.reconnect_delay_set(min_delay=1, max_delay=30)
            if os.environ.get("TRACKER_ALLOW_INSECURE_DEVELOPMENT") != "true":
                self.mqtt_client.tls_set(ca_certs=os.environ.get("TRACKER_MQTT_CA") or None)
            elif self.mqtt_host not in ("localhost", "127.0.0.1", "::1"):
                raise ValueError("Insecure development transport requires a loopback broker")
            self.mqtt_client.connect(self.mqtt_host, self.mqtt_port, 60)
            self.mqtt_client.loop_start()
        except Exception as e:
            raise RuntimeError("Authenticated MQTT connection failed") from e

    def run(self, interval=5):
        self.open_serial()
        self.init_modem()
        self.connect_mqtt()

        print(f"\n[+] Daemon running. Polling telemetry every {interval}s (Ctrl+C to stop)...")
        telemetry_topic = f"devices/{self.uuid}/telemetry"

        try:
            while True:
                gnss_raw = self.send_at("AT+CGNSSINFO")
                gnss_data = self.parse_gnss_info(gnss_raw) or {
                    "has_fix": False, "lat": 0.0, "lng": 0.0, "altitude": 0.0, "speed": 0.0, "heading": 0.0
                }
                csq = self.get_csq()

                payload = {
                    "device_uuid": self.uuid,
                    "secret": self.secret,
                    "lat": gnss_data["lat"],
                    "lng": gnss_data["lng"],
                    "speed": gnss_data["speed"],
                    "heading": gnss_data["heading"],
                    "altitude": gnss_data["altitude"],
                    "satellites": 0,
                    "csq": csq,
                    "relay_cut": self.relay_state,
                    "has_fix": gnss_data["has_fix"],
                    "timestamp": int(time.time())
                }

                json_str = json.dumps(payload)
                print(f"[TELEMETRY] fix={gnss_data['has_fix']} bytes={len(json_str)}")

                if self.mqtt_client and self.mqtt_client.is_connected():
                    self.mqtt_client.publish(telemetry_topic, json_str, qos=1)

                time.sleep(interval)
        except KeyboardInterrupt:
            print("\n[*] Stopping daemon...")
        finally:
            if self.ser and self.ser.is_open:
                self.ser.close()
            if self.mqtt_client:
                self.mqtt_client.loop_stop()
                self.mqtt_client.disconnect()

def main():
    parser = argparse.ArgumentParser(description="SIM7670G User Space Tracker Daemon")
    parser.add_argument("--port", default=DEFAULT_PORT, help="Serial AT port (default: /dev/ttyACM0)")
    parser.add_argument("--baud", type=int, default=DEFAULT_BAUD, help="Baud rate (default: 115200)")
    parser.add_argument("--device", default=DEFAULT_DEVICE_UUID, help="Device UUID")
    parser.add_argument("--secret", default=DEFAULT_SECRET, help="Device Secret")
    parser.add_argument("--broker", default=DEFAULT_MQTT_HOST, help="MQTT Broker host")
    parser.add_argument("--broker-port", type=int, default=DEFAULT_MQTT_PORT, help="MQTT Broker port")
    parser.add_argument("--interval", type=int, default=5, help="Telemetry interval in seconds")
    args = parser.parse_args()

    daemon = Simcom7670Daemon(
        port=args.port,
        baud=args.baud,
        uuid=args.device,
        secret=args.secret,
        mqtt_host=args.broker,
        mqtt_port=args.broker_port
    )
    if not 1 <= args.interval <= 300:
        parser.error("interval must be between 1 and 300 seconds")
    daemon.run(interval=args.interval)

if __name__ == "__main__":
    main()
