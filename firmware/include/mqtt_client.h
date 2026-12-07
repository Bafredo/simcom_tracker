#ifndef MQTT_CLIENT_H
#define MQTT_CLIENT_H

#include <Arduino.h>
#include "sim7670_driver.h"

class SimpleMQTT {

public:

    explicit SimpleMQTT(
        SIM7670Driver& modem
    );

    bool connect(
        const char* clientId
    );

    bool subscribe(
        const char* topic
    );

    bool publish(
        const char* topic,
        const String& payload
    );

    bool loop();

    bool connected();

    void disconnect();

private:

    SIM7670Driver& modem;

    bool mqttConnected = false;

    uint16_t packetId = 1;

    void appendString(
        uint8_t* buffer,
        size_t& index,
        const char* value
    );

    size_t encodeRemainingLength(
        uint8_t* buffer,
        size_t value
    );

    bool sendPacket(
        uint8_t* packet,
        size_t length
    );

    bool waitForConnAck();

    bool waitForSubAck(
        uint16_t expectedPacketId
    );

    bool sendPing();
};

#endif