#!/usr/bin/env bash
# ============================================================
# SimComTrack Agent Installer & Auto-Start Configuration
# ============================================================

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_NAME="simcomtrack_agent"
INSTALL_BIN="/usr/local/bin/${BIN_NAME}"
SERVICE_FILE="/etc/systemd/system/simcomtrack.service"
UDEV_FILE="/etc/udev/rules.d/99-simcom.rules"

echo "=========================================================="
echo " Installing SimComTrack Agent & Auto-Start Configuration"
echo "=========================================================="

# 1. Compile binary if not already present
if [ ! -f "${SCRIPT_DIR}/${BIN_NAME}" ]; then
    echo "[*] Compiling ${BIN_NAME}..."
    gcc -O2 -Wall -Wextra "${SCRIPT_DIR}/src/agent.c" -o "${SCRIPT_DIR}/${BIN_NAME}"
fi

# 2. Copy binary to system path
echo "[*] Installing binary to ${INSTALL_BIN}..."
sudo cp "${SCRIPT_DIR}/${BIN_NAME}" "${INSTALL_BIN}"
sudo chmod 755 "${INSTALL_BIN}"

# 3. Install udev rules
echo "[*] Installing udev rules to ${UDEV_FILE}..."
sudo cp "${SCRIPT_DIR}/99-simcom.rules" "${UDEV_FILE}"
sudo udevadm control --reload-rules
sudo udevadm trigger

# 4. Install systemd auto-start service
echo "[*] Installing systemd service to ${SERVICE_FILE}..."
sudo cp "${SCRIPT_DIR}/simcomtrack.service" "${SERVICE_FILE}"
sudo systemctl daemon-reload
sudo systemctl enable simcomtrack.service
sudo systemctl restart simcomtrack.service

echo ""
echo "[+] Installation complete!"
echo "[+] SimComTrack Agent service is enabled and auto-starts on boot / USB attach."
echo "    Check status with: sudo systemctl status simcomtrack.service"
echo "    View logs with:   sudo journalctl -u simcomtrack.service -f"
