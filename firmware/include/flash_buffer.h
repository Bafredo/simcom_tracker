#ifndef FLASH_BUFFER_H
#define FLASH_BUFFER_H

#include <Arduino.h>
#include <LittleFS.h>
#include "config.h"

class FlashBuffer {
public:
    static bool begin();
    static bool appendRecord(const String& jsonRecord);
    static int getPendingRecordCount();
    static bool popRecord(String& outRecord);
    static void clearBuffer();
};

#endif // FLASH_BUFFER_H
