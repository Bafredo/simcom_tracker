#ifndef SIM7670_DRIVER_H
#define SIM7670_DRIVER_H

#include <Arduino.h>
#include "config.h"

struct GPSFixData {
    bool valid = false;
    float latitude = 0.0f;
    float longitude = 0.0f;
    float speedKmH = 0.0f;
    float heading = 0.0f;
    float altitude = 0.0f;
    int satellites = 0;
    uint32_t utcTimestamp = 0;
};

class SIM7670Driver {

public:

    SIM7670Driver();

    void begin();
    void powerCycleModem();

    bool testAT();
    bool initLTE(const char* apn);
    bool checkNetworkRegistration();

    int getRSSI();

    bool enableGNSS();
    bool disableGNSS();
    bool readGNSS(GPSFixData& fix);

    String sendATCommand(
        const char* cmd,
        uint32_t timeoutMs = 2000,
        const char* expectedReply = "OK"
    );

    // TCP socket
    bool openTCP(
        const char* host,
        uint16_t port
    );

    bool closeTCP();

    bool sendTCP(
        const uint8_t* data,
        size_t length
    );

    bool sendTCP(
        const String& data
    );

    String readTCP(
        uint32_t timeoutMs = 1000
    );

    bool isSocketOpen();

private:

    HardwareSerial modemSerial;

    bool networkSocketOpen = false;
};

#endif