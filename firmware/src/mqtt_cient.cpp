#include "mqtt_client.h"

SimpleMQTT::SimpleMQTT(
    SIM7670Driver& modem
)
    : modem(modem) {
}

// ============================================================
// MQTT string
// ============================================================

void SimpleMQTT::appendString(
    uint8_t* buffer,
    size_t& index,
    const char* value
) {

    uint16_t length =
        strlen(value);

    buffer[index++] =
        (length >> 8) & 0xFF;

    buffer[index++] =
        length & 0xFF;

    memcpy(
        &buffer[index],
        value,
        length
    );

    index += length;
}

// ============================================================
// Remaining length encoding
// ============================================================

size_t SimpleMQTT::encodeRemainingLength(
    uint8_t* buffer,
    size_t value
) {

    size_t index = 0;

    do {

        uint8_t encoded =
            value % 128;

        value /= 128;

        if (value > 0) {
            encoded |= 128;
        }

        buffer[index++] =
            encoded;

    } while (value > 0);

    return index;
}

// ============================================================
// Send packet
// ============================================================

bool SimpleMQTT::sendPacket(
    uint8_t* packet,
    size_t length
) {

    return modem.sendTCP(
        packet,
        length
    );
}

// ============================================================
// MQTT CONNECT
// ============================================================

bool SimpleMQTT::connect(
    const char* clientId
) {

    mqttConnected = false;
#ifndef TRACKER_ALLOW_INSECURE_DEVELOPMENT
    Serial.println("[MQTT] Refused: verify vendor TLS transport before production use.");
    return false;
#endif

    Serial.println(
        "[MQTT] Opening TCP connection..."
    );

    if (!modem.isSocketOpen()) {

        if (
            !modem.openTCP(
                MQTT_BROKER_HOST,
                MQTT_BROKER_PORT
            )
        ) {

            Serial.println(
                "[MQTT] TCP connection failed."
            );

            return false;
        }
    }

    uint8_t packet[256];

    size_t index = 0;

    packet[index++] =
        0x10;

    uint8_t body[240];

    size_t bodyIndex = 0;

    // MQTT protocol name
    appendString(
        body,
        bodyIndex,
        "MQTT"
    );

    // Protocol level 4 = MQTT 3.1.1
    body[bodyIndex++] =
        0x04;

    // MQTT username = enrolled hardware UUID; password = random telemetry key.
    if(clientId == nullptr || strlen(clientId)>64 || strlen(DEVICE_SECRET)<32 || strlen(DEVICE_SECRET)>64 || strlen(DEVICE_UUID)>64)return false;
    body[bodyIndex++] = 0xC2;

    // Keep alive = 60 sec
    body[bodyIndex++] =
        0x00;

    body[bodyIndex++] =
        0x3C;

    // Client ID
    appendString(
        body,
        bodyIndex,
        clientId
    );

    appendString(body,bodyIndex,DEVICE_UUID);
    appendString(body,bodyIndex,DEVICE_SECRET);

    uint8_t remaining[4];

    size_t remainingLengthBytes =
        encodeRemainingLength(
            remaining,
            bodyIndex
        );

    memcpy(
        &packet[index],
        remaining,
        remainingLengthBytes
    );

    index +=
        remainingLengthBytes;

    memcpy(
        &packet[index],
        body,
        bodyIndex
    );

    index +=
        bodyIndex;

    Serial.println(
        "[MQTT] Sending CONNECT..."
    );

    if (
        !sendPacket(
            packet,
            index
        )
    ) {

        return false;
    }

    return waitForConnAck();
}

// ============================================================
// CONNACK
// ============================================================

bool SimpleMQTT::waitForConnAck() {

    uint32_t start =
        millis();

    while (
        millis() - start <
        10000
    ) {

        String data =
            modem.readTCP(1000);

        if (data.length() == 0) {
            continue;
        }

        Serial.print(
            "[MQTT RX] "
        );

        for (
            size_t i = 0;
            i < data.length();
            i++
        ) {

            Serial.printf(
                "%02X ",
                (uint8_t)data[i]
            );
        }

        Serial.println();

        // MQTT CONNACK:
        //
        // 20 02 00 00
        //
        // Packet type 2
        // Remaining length 2
        // ACK flags
        // Return code

        for (
            size_t i = 0;
            i + 3 < data.length();
            i++
        ) {

            uint8_t b =
                data[i];

            if (
                b == 0x20 &&
                (uint8_t)data[i + 1] == 0x02
            ) {

                uint8_t returnCode =
                    data[i + 3];

                if (returnCode == 0) {

                    Serial.println(
                        "[MQTT] CONNACK accepted."
                    );

                    mqttConnected = true;

                    return true;
                }

                Serial.printf(
                    "[MQTT] Broker rejected connection. Code=%d\n",
                    returnCode
                );

                return false;
            }
        }
    }

    Serial.println(
        "[MQTT] CONNACK timeout."
    );

    return false;
}

// ============================================================
// SUBSCRIBE
// ============================================================

bool SimpleMQTT::subscribe(
    const char* topic
) {

    if (!mqttConnected) {
        return false;
    }

    uint16_t id =
        packetId++;

    uint8_t packet[256];

    size_t index = 0;

    packet[index++] =
        0x82;

    uint8_t body[240];

    size_t bodyIndex = 0;

    body[bodyIndex++] =
        (id >> 8) & 0xFF;

    body[bodyIndex++] =
        id & 0xFF;

    appendString(
        body,
        bodyIndex,
        topic
    );

    // QoS 0
    body[bodyIndex++] =
        0x00;

    uint8_t remaining[4];

    size_t remainingBytes =
        encodeRemainingLength(
            remaining,
            bodyIndex
        );

    memcpy(
        &packet[index],
        remaining,
        remainingBytes
    );

    index += remainingBytes;

    memcpy(
        &packet[index],
        body,
        bodyIndex
    );

    index += bodyIndex;

    Serial.print(
        "[MQTT] SUBSCRIBE "
    );

    Serial.println(topic);

    if (
        !sendPacket(
            packet,
            index
        )
    ) {

        return false;
    }

    return waitForSubAck(id);
}

// ============================================================
// SUBACK
// ============================================================

bool SimpleMQTT::waitForSubAck(
    uint16_t expectedPacketId
) {

    uint32_t start =
        millis();

    while (
        millis() - start <
        5000
    ) {

        String data =
            modem.readTCP(1000);

        if (data.length() < 5) {
            continue;
        }

        for (
            size_t i = 0;
            i + 4 < data.length();
            i++
        ) {

            if (
                (uint8_t)data[i] ==
                    0x90
            ) {

                uint16_t id =
                    ((uint8_t)data[i + 2] << 8) |
                    (uint8_t)data[i + 3];

                if (
                    id ==
                    expectedPacketId
                ) {

                    uint8_t result =
                        data[i + 4];

                    if (result == 0) {

                        Serial.println(
                            "[MQTT] SUBSCRIBE accepted."
                        );

                        return true;
                    }
                }
            }
        }
    }

    Serial.println(
        "[MQTT] SUBACK timeout."
    );

    return false;
}

// ============================================================
// PUBLISH
// ============================================================

bool SimpleMQTT::publish(
    const char* topic,
    const String& payload
) {

    if (!mqttConnected || topic == nullptr || strlen(topic) + payload.length() + 2 > 1000) {
        return false;
    }

    uint8_t packet[1024];

    size_t index = 0;

    // PUBLISH QoS 0
    packet[index++] =
        0x30;

    uint8_t body[1000];

    size_t bodyIndex = 0;

    appendString(
        body,
        bodyIndex,
        topic
    );

    memcpy(
        &body[bodyIndex],
        payload.c_str(),
        payload.length()
    );

    bodyIndex +=
        payload.length();

    uint8_t remaining[4];

    size_t remainingBytes =
        encodeRemainingLength(
            remaining,
            bodyIndex
        );

    memcpy(
        &packet[index],
        remaining,
        remainingBytes
    );

    index += remainingBytes;

    memcpy(
        &packet[index],
        body,
        bodyIndex
    );

    index += bodyIndex;

    Serial.print(
        "[MQTT] Publishing to "
    );

    Serial.println(topic);

    return sendPacket(
        packet,
        index
    );
}

// ============================================================
// MQTT LOOP
// ============================================================

bool SimpleMQTT::loop() {

    if (!mqttConnected) {
        return false;
    }

    String data =
        modem.readTCP(10);

    if (data.length() == 0) {
        return true;
    }

    Serial.print(
        "[MQTT RX] "
    );

    for (
        size_t i = 0;
        i < data.length();
        i++
    ) {

        Serial.printf(
            "%02X ",
            (uint8_t)data[i]
        );
    }

    Serial.println();

    // PINGRESP
    if (
        data.indexOf(
            (char)0xD0
        ) != -1
    ) {

        Serial.println(
            "[MQTT] PINGRESP"
        );
    }

    return true;
}

// ============================================================
// PING
// ============================================================

bool SimpleMQTT::sendPing() {

    uint8_t packet[2] = {
        0xC0,
        0x00
    };

    return sendPacket(
        packet,
        2
    );
}

// ============================================================
// Connected
// ============================================================

bool SimpleMQTT::connected() {

    return mqttConnected &&
           modem.isSocketOpen();
}

// ============================================================
// Disconnect
// ============================================================

void SimpleMQTT::disconnect() {

    if (mqttConnected) {

        uint8_t packet[2] = {
            0xE0,
            0x00
        };

        sendPacket(
            packet,
            2
        );
    }

    mqttConnected = false;

    modem.closeTCP();
}