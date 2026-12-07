#include "flash_buffer.h"

bool FlashBuffer::begin() {
    if (!LittleFS.begin(true)) {
        Serial.println("[FS] LittleFS Mount Failed!");
        return false;
    }
    Serial.println("[FS] LittleFS Mounted Successfully.");
    return true;
}

bool FlashBuffer::appendRecord(const String& jsonRecord) {
    File f = LittleFS.open(OFFLINE_BUFFER_PATH, FILE_APPEND);
    if (!f) {
        Serial.println("[FS] Failed to open offline buffer file for append");
        return false;
    }
    f.println(jsonRecord);
    f.close();
    Serial.println("[FS] Telemetry record saved to offline flash buffer.");
    return true;
}

int FlashBuffer::getPendingRecordCount() {
    if (!LittleFS.exists(OFFLINE_BUFFER_PATH)) return 0;
    File f = LittleFS.open(OFFLINE_BUFFER_PATH, FILE_READ);
    if (!f) return 0;

    int count = 0;
    while (f.available()) {
        String line = f.readStringUntil('\n');
        if (line.length() > 5) count++;
    }
    f.close();
    return count;
}

bool FlashBuffer::popRecord(String& outRecord) {
    if (!LittleFS.exists(OFFLINE_BUFFER_PATH)) return false;
    File f = LittleFS.open(OFFLINE_BUFFER_PATH, FILE_READ);
    if (!f) return false;

    outRecord = f.readStringUntil('\n');
    outRecord.trim();

    String remainingLines = "";
    while (f.available()) {
        remainingLines += f.readStringUntil('\n') + "\n";
    }
    f.close();

    // Rewrite remaining buffer file
    File rewriteFile = LittleFS.open(OFFLINE_BUFFER_PATH, FILE_WRITE);
    if (rewriteFile) {
        rewriteFile.print(remainingLines);
        rewriteFile.close();
    }

    return outRecord.length() > 5;
}

void FlashBuffer::clearBuffer() {
    if (LittleFS.exists(OFFLINE_BUFFER_PATH)) {
        LittleFS.remove(OFFLINE_BUFFER_PATH);
        Serial.println("[FS] Offline buffer cleared.");
    }
}
