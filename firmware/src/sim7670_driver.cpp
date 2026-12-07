#include "sim7670_driver.h"

SIM7670Driver::SIM7670Driver()
    : modemSerial(2) {
}

// ============================================================
// UART
// ============================================================

void SIM7670Driver::begin() {

    modemSerial.begin(
        115200,
        SERIAL_8N1,
        SIM7670_RX_PIN,
        SIM7670_TX_PIN
    );

    pinMode(SIM7670_PWR_PIN, OUTPUT);

    digitalWrite(SIM7670_PWR_PIN, LOW);
}

// ============================================================
// Power
// ============================================================

void SIM7670Driver::powerCycleModem() {

    Serial.println(
        "[MODEM] Toggling PWRKEY pin..."
    );

    digitalWrite(SIM7670_PWR_PIN, HIGH);
    delay(1500);

    digitalWrite(SIM7670_PWR_PIN, LOW);

    delay(3000);
}

// ============================================================
// AT command
// ============================================================

String SIM7670Driver::sendATCommand(
    const char* cmd,
    uint32_t timeoutMs,
    const char* expectedReply
) {

    while (modemSerial.available()) {
        modemSerial.read();
    }

    Serial.print("> ");
    Serial.println(cmd);

    modemSerial.println(cmd);

    String response;

    uint32_t start = millis();

    while (millis() - start < timeoutMs) {

        while (modemSerial.available()) {

            char c = modemSerial.read();

            response += c;

            Serial.write(c);
        }

        if (
            expectedReply != nullptr &&
            response.indexOf(expectedReply) != -1
        ) {
            break;
        }

        delay(1);
    }

    Serial.println();

    return response;
}

// ============================================================
// AT test
// ============================================================

bool SIM7670Driver::testAT() {

    for (int i = 0; i < 5; i++) {

        String response =
            sendATCommand(
                "AT",
                1000,
                "OK"
            );

        if (response.indexOf("OK") != -1) {
            return true;
        }

        delay(500);
    }

    return false;
}

// ============================================================
// LTE
// ============================================================

bool SIM7670Driver::initLTE(
    const char* apn
) {

    sendATCommand(
        "ATE0",
        1000,
        "OK"
    );

    sendATCommand(
        "AT+CMEE=2",
        1000,
        "OK"
    );

    String cpin =
        sendATCommand(
            "AT+CPIN?",
            3000,
            "OK"
        );

    if (cpin.indexOf("READY") == -1) {

        Serial.println(
            "[LTE] SIM is not ready."
        );

        return false;
    }

    String apnCommand =
        String("AT+CGDCONT=1,\"IP\",\"") +
        apn +
        "\"";

    sendATCommand(
        apnCommand.c_str(),
        3000,
        "OK"
    );

    sendATCommand(
        "AT+CGATT=1",
        15000,
        "OK"
    );

    // Activate PDP context
    sendATCommand(
        "AT+CGACT=1,1",
        10000,
        "OK"
    );

    return checkNetworkRegistration();
}

// ============================================================
// Network registration
// ============================================================

bool SIM7670Driver::checkNetworkRegistration() {

    String response =
        sendATCommand(
            "AT+CEREG?",
            3000,
            "OK"
        );

    if (
        response.indexOf(",1") != -1 ||
        response.indexOf(",5") != -1
    ) {
        return true;
    }

    return false;
}

// ============================================================
// RSSI
// ============================================================

int SIM7670Driver::getRSSI() {

    String response =
        sendATCommand(
            "AT+CSQ",
            2000,
            "OK"
        );

    int index =
        response.indexOf("+CSQ:");

    if (index == -1) {
        return -113;
    }

    int comma =
        response.indexOf(
            ',',
            index
        );

    if (comma == -1) {
        return -113;
    }

    int raw =
        response.substring(
            index + 5,
            comma
        ).toInt();

    if (raw == 99) {
        return -113;
    }

    return -113 + (raw * 2);
}

// ============================================================
// GNSS
// ============================================================

bool SIM7670Driver::enableGNSS() {

    String response =
        sendATCommand(
            "AT+CGNSPWR=1",
            3000,
            "OK"
        );

    return response.indexOf("OK") != -1;
}

bool SIM7670Driver::disableGNSS() {

    String response =
        sendATCommand(
            "AT+CGNSPWR=0",
            3000,
            "OK"
        );

    return response.indexOf("OK") != -1;
}

// ============================================================
// GNSS reading
// ============================================================

bool SIM7670Driver::readGNSS(
    GPSFixData& fix
) {

    fix.valid = false;

    String response =
        sendATCommand(
            "AT+CGNSINF",
            3000,
            "OK"
        );

    int index =
        response.indexOf("+CGNSINF:");

    if (index == -1) {
        return false;
    }

    String data =
        response.substring(index + 9);

    data.trim();

    String fields[20];

    int fieldCount = 0;
    int start = 0;

    for (
        int i = 0;
        i <= data.length();
        i++
    ) {

        if (
            i == data.length() ||
            data.charAt(i) == ','
        ) {

            if (fieldCount < 20) {

                fields[fieldCount] =
                    data.substring(
                        start,
                        i
                    );

                fields[fieldCount].trim();

                fieldCount++;
            }

            start = i + 1;
        }
    }

    if (fieldCount < 8) {
        return false;
    }

    // CGNSINF format:
    //
    // 0 GNSS run status
    // 1 Fix status
    // 2 UTC
    // 3 Latitude
    // 4 Longitude
    // 5 Altitude
    // 6 Speed
    // 7 Course
    // ...
    // 14 satellites

    if (fields[1] != "1") {
        return false;
    }

    fix.latitude =
        fields[3].toFloat();

    fix.longitude =
        fields[4].toFloat();

    fix.altitude =
        fields[5].toFloat();

    // CGNSINF speed is km/h on SIMCom GNSS.
    fix.speedKmH =
        fields[6].toFloat();

    fix.heading =
        fields[7].toFloat();

    if (fieldCount > 14) {

        fix.satellites =
            fields[14].toInt();
    }

    if (
        fix.latitude == 0.0f &&
        fix.longitude == 0.0f
    ) {
        return false;
    }

    fix.valid = true;

    // We don't currently have a reliable UTC parser.
    // Use ESP32 uptime for demonstration.
    fix.utcTimestamp =
        millis() / 1000;

    return true;
}

// ============================================================
// TCP OPEN
// ============================================================

bool SIM7670Driver::openTCP(
    const char* host,
    uint16_t port
) {

    Serial.println(
        "[TCP] Opening SIM7670 network service..."
    );

    String netStatus =
        sendATCommand(
            "AT+NETOPEN?",
            3000,
            "OK"
        );

    if (
        netStatus.indexOf(
            "+NETOPEN: 1"
        ) == -1
    ) {

        String openNetwork =
            sendATCommand(
                "AT+NETOPEN",
                10000,
                "OK"
            );

        Serial.println(
            "[TCP] NETOPEN response:"
        );

        Serial.println(openNetwork);
    }

    delay(1000);

    String command =
        String("AT+CIPOPEN=0,\"TCP\",\"") +
        host +
        "\"," +
        String(port);

    Serial.println(
        "[TCP] Opening TCP socket..."
    );

    while (modemSerial.available()) {
        modemSerial.read();
    }

    modemSerial.println(command);

    Serial.println(
        "> " + command
    );

    String response;

    uint32_t start = millis();

    // IMPORTANT:
    // CIPOPEN result is asynchronous.
    // Don't stop merely because the command returns "OK".

    while (millis() - start < 20000) {

        while (modemSerial.available()) {

            char c =
                modemSerial.read();

            response += c;

            Serial.write(c);
        }

        if (
            response.indexOf(
                "+CIPOPEN: 0,0"
            ) != -1
        ) {

            networkSocketOpen = true;

            Serial.println(
                "[TCP] TCP SOCKET OPEN."
            );

            return true;
        }

        if (
            response.indexOf(
                "+CIPOPEN: 0,"
            ) != -1
        ) {

            Serial.println(
                "[TCP] TCP SOCKET FAILED."
            );

            networkSocketOpen = false;

            return false;
        }

        delay(1);
    }

    Serial.println(
        "[TCP] CIPOPEN timed out."
    );

    return false;
}

// ============================================================
// TCP CLOSE
// ============================================================

bool SIM7670Driver::closeTCP() {

    String response =
        sendATCommand(
            "AT+CIPCLOSE=0",
            5000,
            "OK"
        );

    networkSocketOpen = false;

    return response.indexOf("OK") != -1;
}

// ============================================================
// TCP SEND
// ============================================================

bool SIM7670Driver::sendTCP(
    const uint8_t* data,
    size_t length
) {

    if (!networkSocketOpen) {
        return false;
    }

    String command =
        String("AT+CIPSEND=0,") +
        String(length);

    while (modemSerial.available()) {
        modemSerial.read();
    }

    modemSerial.println(command);

    Serial.print("[TCP TX] ");
    Serial.print(length);
    Serial.println(" bytes");

    String response;

    uint32_t start = millis();

    // Wait for prompt.
    while (millis() - start < 5000) {

        while (modemSerial.available()) {

            char c =
                modemSerial.read();

            response += c;

            Serial.write(c);

            if (
                c == '>' ||
                response.indexOf(">") != -1
            ) {
                goto SEND_DATA;
            }
        }

        delay(1);
    }

    Serial.println(
        "[TCP] CIPSEND prompt timeout."
    );

    return false;

SEND_DATA:

    modemSerial.write(
        data,
        length
    );

    start = millis();

    response = "";

    while (millis() - start < 10000) {

        while (modemSerial.available()) {

            char c =
                modemSerial.read();

            response += c;

            Serial.write(c);
        }

        if (
            response.indexOf(
                "+CIPSEND:"
            ) != -1
        ) {

            return true;
        }

        if (
            response.indexOf(
                "ERROR"
            ) != -1
        ) {

            return false;
        }

        delay(1);
    }

    return false;
}

bool SIM7670Driver::sendTCP(
    const String& data
) {

    return sendTCP(
        reinterpret_cast<const uint8_t*>(
            data.c_str()
        ),
        data.length()
    );
}

// ============================================================
// TCP RECEIVE
// ============================================================

String SIM7670Driver::readTCP(
    uint32_t timeoutMs
) {

    if (!networkSocketOpen) {
        return "";
    }

    String response;

    uint32_t start = millis();

    while (
        millis() - start <
        timeoutMs
    ) {

        while (modemSerial.available()) {

            char c =
                modemSerial.read();

            response += c;
        }

        delay(1);
    }

    return response;
}

// ============================================================
// SOCKET STATUS
// ============================================================

bool SIM7670Driver::isSocketOpen() {

    return networkSocketOpen;
}