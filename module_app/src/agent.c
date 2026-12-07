/**
 * @file agent.c
 * @brief High-Performance SIMCom SIM7670G User-Space Tracker Daemon
 * 
 * Auto-detects the connected SIMCom LTE module, extracts its hardware IMEI
 * as the device credential, initializes modem & GNSS engines, and publishes
 * real-time telemetry to the SimComTrack backend.
 */

#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdbool.h>
#include <stdint.h>
#include <unistd.h>
#include <fcntl.h>
#include <termios.h>
#include <errno.h>
#include <signal.h>
#include <time.h>
#include <sys/types.h>
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <netdb.h>
#include <limits.h>
#ifdef TRACKER_USE_OPENSSL
#include <openssl/ssl.h>
#include <openssl/err.h>
static SSL_CTX *g_tls_ctx;
static SSL *g_tls;
#endif

#define DEFAULT_TTY_PORT     "/dev/ttyACM0"
#define DEFAULT_MQTT_HOST    "localhost"
#define DEFAULT_MQTT_PORT    2354
#define DEFAULT_INTERVAL_SEC 5

static volatile bool g_running = true;
static int g_serial_fd = -1;
static int g_mqtt_sock = -1;
static char g_imei[32] = {0};
static char g_secret[80] = {0};
static bool g_relay_cut = false;

// Signal handler for clean exit
static void handle_signal(int sig) {
    (void)sig;
    g_running = false;
}

// ============================================================
// Serial / AT Command Helper Functions
// ============================================================

static int open_serial(const char *port) {
    int fd = open(port, O_RDWR | O_NOCTTY | O_NDELAY);
    if (fd < 0) {
        perror("[-] Failed to open serial port");
        return -1;
    }

    fcntl(fd, F_SETFL, 0);

    struct termios tty;
    memset(&tty, 0, sizeof(tty));
    if (tcgetattr(fd, &tty) != 0) {
        perror("[-] tcgetattr error");
        close(fd);
        return -1;
    }

    cfsetospeed(&tty, B115200);
    cfsetispeed(&tty, B115200);

    tty.c_cflag &= ~PARENB;        // No parity
    tty.c_cflag &= ~CSTOPB;        // 1 stop bit
    tty.c_cflag &= ~CSIZE;
    tty.c_cflag |= CS8;            // 8 data bits
    tty.c_cflag &= ~CRTSCTS;       // No hardware flow control
    tty.c_cflag |= (CLOCAL | CREAD); // Enable reading, ignore ctrl lines

    tty.c_lflag &= ~(ICANON | ECHO | ECHOE | ISIG); // Raw input
    tty.c_iflag &= ~(IXON | IXOFF | IXANY);         // Disable software flow ctrl
    tty.c_iflag &= ~(IGNBRK | BRKINT | PARMRK | ISTRIP | INLCR | IGNCR | ICRNL);
    tty.c_oflag &= ~OPOST;                          // Raw output

    tty.c_cc[VMIN] = 0;
    tty.c_cc[VTIME] = 10;          // 1.0 second timeout

    if (tcsetattr(fd, TCSANOW, &tty) != 0) {
        perror("[-] tcsetattr error");
        close(fd);
        return -1;
    }

    tcflush(fd, TCIOFLUSH);
    return fd;
}

static int send_at(int fd, const char *cmd, char *response_buf, size_t max_len, int wait_ms) {
    if (fd < 0 || !cmd) return -1;

    tcflush(fd, TCIOFLUSH);

    char full_cmd[256];
    snprintf(full_cmd, sizeof(full_cmd), "%s\r\n", cmd);
    ssize_t written = write(fd, full_cmd, strlen(full_cmd));
    if (written < 0) return -1;

    usleep(wait_ms * 1000);

    if (response_buf && max_len > 0) {
        memset(response_buf, 0, max_len);
        ssize_t bytes_read = read(fd, response_buf, max_len - 1);
        if (bytes_read > 0) {
            response_buf[bytes_read] = '\0';
        }
    }
    return 0;
}

// ============================================================
// Modem Initialization & Dynamic IMEI Extraction
// ============================================================

static bool query_imei(int fd, char *out_imei, size_t max_len) {
    char buf[512];
    send_at(fd, "AT+CGSN", buf, sizeof(buf), 250);

    // Parse numeric line
    char *line = strtok(buf, "\r\n");
    while (line) {
        while (*line == ' ') line++;
        if (strlen(line) >= 14 && strlen(line) <= 18 && strspn(line,"0123456789") == strlen(line)) {
            strncpy(out_imei, line, max_len - 1);
            return true;
        }
        line = strtok(NULL, "\r\n");
    }

    // Fallback: try AT+SIMEI?
    send_at(fd, "AT+SIMEI?", buf, sizeof(buf), 250);
    char *p = strstr(buf, "+SIMEI:");
    if (p) {
        p += 7;
        while (*p == ' ') p++;
        size_t idx = 0;
        while (*p >= '0' && *p <= '9' && idx < max_len - 1) {
            out_imei[idx++] = *p++;
        }
        out_imei[idx] = '\0';
        if (strlen(out_imei) >= 14) return true;
    }

    return false;
}

static void configure_module(int fd) {
    char buf[512];
    printf("[*] Configuring SIM7670G module auto-start parameters...\n");

    send_at(fd, "ATE0", buf, sizeof(buf), 100);          // Disable command echo
    send_at(fd, "AT+CFUN=1", buf, sizeof(buf), 300);     // Full phone functionality
    send_at(fd, "AT+CGNSSPWR=1", buf, sizeof(buf), 400); // Auto-start GNSS engine
    send_at(fd, "AT+CGNSSMODE=15", buf, sizeof(buf), 200); // GPS + GLONASS + Galileo + BeiDou
    send_at(fd, "AT+CAGPS", buf, sizeof(buf), 300);      // Trigger Assisted GPS (A-GPS)

    // Check SIM
    send_at(fd, "AT+CPIN?", buf, sizeof(buf), 200);
    printf("    • SIM State: %s", strstr(buf, "+CPIN") ? strstr(buf, "+CPIN") : "OK\n");

    // Check LTE registration
    send_at(fd, "AT+CEREG?", buf, sizeof(buf), 200);
    printf("    • LTE Registration: %s", strstr(buf, "+CEREG") ? strstr(buf, "+CEREG") : "OK\n");
}

// ============================================================
// GNSS Data Parsing
// ============================================================

typedef struct {
    bool has_fix;
    double lat;
    double lng;
    float speed;
    float heading;
    float altitude;
    int satellites;
} gnss_fix_t;

static gnss_fix_t parse_gnss(int fd) {
    gnss_fix_t fix = {false, 0.0, 0.0, 0.0, 0.0, 0.0, 0};
    char buf[512];
    send_at(fd, "AT+CGNSSINFO", buf, sizeof(buf), 350);

    char *p = strstr(buf, "+CGNSSINFO:");
    if (!p) return fix;

    p += 11;
    while (*p == ' ') p++;

    // Split CSV tokens
    char *tokens[25] = {0};
    int count = 0;
    char *saveptr = NULL;
    char *token = strtok_r(p, ",\r\n", &saveptr);
    while (token && count < 25) {
        tokens[count++] = token;
        token = strtok_r(NULL, ",\r\n", &saveptr);
    }

    // Format for SIM7670G 5 constellations: mode, GPS, GLONASS, BEIDOU, GALILEO, lat, N/S, lon, E/W...
    // Latitude and Longitude are in direct decimal degrees (e.g. 0.279865, N, 34.740818, E)
    if (count >= 9 && tokens[5] && strchr(tokens[5], '.') && tokens[6] && (tokens[6][0] == 'N' || tokens[6][0] == 'S')) {
        double lat = atof(tokens[5]);
        if (tokens[6][0] == 'S') lat = -lat;

        double lon = atof(tokens[7]);
        if (tokens[8] && tokens[8][0] == 'W') lon = -lon;

        fix.has_fix = true;
        fix.lat = lat;
        fix.lng = lon;
        if (count > 11 && tokens[11]) fix.altitude = atof(tokens[11]);
        if (count > 12 && tokens[12]) fix.speed = atof(tokens[12]);
        if (count > 13 && tokens[13]) fix.heading = atof(tokens[13]);
        
        int sats = 0;
        if (tokens[1]) sats += atoi(tokens[1]);
        if (tokens[2]) sats += atoi(tokens[2]);
        if (tokens[3]) sats += atoi(tokens[3]);
        if (tokens[4]) sats += atoi(tokens[4]);
        fix.satellites = sats;
    }
    // Fallback for older 4-constellation format (mode, GPS, GLONASS, BEIDOU, lat, N/S, lon, E/W...)
    else if (count >= 8 && tokens[4] && strchr(tokens[4], '.') && tokens[5] && (tokens[5][0] == 'N' || tokens[5][0] == 'S')) {
        double raw_lat = atof(tokens[4]);
        int lat_deg = (int)(raw_lat / 100);
        double lat = lat_deg + ((raw_lat - (lat_deg * 100)) / 60.0);
        if (tokens[5][0] == 'S') lat = -lat;

        double raw_lon = atof(tokens[6]);
        int lon_deg = (int)(raw_lon / 100);
        double lon = lon_deg + ((raw_lon - (lon_deg * 100)) / 60.0);
        if (tokens[7] && tokens[7][0] == 'W') lon = -lon;

        fix.has_fix = true;
        fix.lat = lat;
        fix.lng = lon;
        if (count > 10 && tokens[10]) fix.altitude = atof(tokens[10]);
        if (count > 11 && tokens[11]) fix.speed = atof(tokens[11]);
        if (count > 12 && tokens[12]) fix.heading = atof(tokens[12]);

        int sats = 0;
        if (tokens[1]) sats += atoi(tokens[1]);
        if (tokens[2]) sats += atoi(tokens[2]);
        if (tokens[3]) sats += atoi(tokens[3]);
        fix.satellites = sats;
    }

    return fix;
}

static int get_csq(int fd) {
    char buf[256];
    send_at(fd, "AT+CSQ", buf, sizeof(buf), 200);
    char *p = strstr(buf, "+CSQ:");
    if (p) {
        return atoi(p + 5);
    }
    return 99;
}

// ============================================================
// Lightweight MQTT v3.1.1 Client (POSIX Sockets)
// ============================================================

static void mqtt_close(int sock) {
#ifdef TRACKER_USE_OPENSSL
    if (g_tls) { SSL_free(g_tls); g_tls = NULL; }
    if (g_tls_ctx) { SSL_CTX_free(g_tls_ctx); g_tls_ctx = NULL; }
#endif
    if (sock >= 0) close(sock);
}
static int mqtt_io(int sock, void *buffer, size_t length, bool writing) {
    size_t done = 0;
    while (done < length) {
        int n;
#ifdef TRACKER_USE_OPENSSL
        if (g_tls) n = writing ? SSL_write(g_tls, (char *)buffer+done, (int)(length-done)) : SSL_read(g_tls, (char *)buffer+done, (int)(length-done));
        else
#endif
        n = (int)(writing ? send(sock, (char *)buffer+done, length-done, MSG_NOSIGNAL) : recv(sock, (char *)buffer+done, length-done, 0));
        if (n < 0 && errno == EINTR) continue;
        if (n <= 0) return -1;
        done += (size_t)n;
    }
    return (int)done;
}
static int mqtt_connect(const char *host, int port, const char *client_id) {
    const char *insecure = getenv("TRACKER_ALLOW_INSECURE_DEVELOPMENT");
    bool plaintext = insecure && !strcmp(insecure, "true");
    if (plaintext && strcmp(host,"localhost") && strcmp(host,"127.0.0.1")) return -1;
#ifndef TRACKER_USE_OPENSSL
    if (!plaintext) { fprintf(stderr,"Verified TLS requires an OpenSSL build; connection refused\n"); return -1; }
#endif
    int sock = socket(AF_INET, SOCK_STREAM, 0);
    if (sock < 0) return -1;

    struct hostent *server = gethostbyname(host);
    if (!server) {
        mqtt_close(sock);
        return -1;
    }

    struct sockaddr_in serv_addr;
    memset(&serv_addr, 0, sizeof(serv_addr));
    serv_addr.sin_family = AF_INET;
    memcpy(&serv_addr.sin_addr.s_addr, server->h_addr, server->h_length);
    serv_addr.sin_port = htons(port);

    if (connect(sock, (struct sockaddr *)&serv_addr, sizeof(serv_addr)) < 0) {
        mqtt_close(sock);
        return -1;
    }

    struct timeval timeout = {10,0};
    setsockopt(sock,SOL_SOCKET,SO_RCVTIMEO,&timeout,sizeof(timeout));
    setsockopt(sock,SOL_SOCKET,SO_SNDTIMEO,&timeout,sizeof(timeout));
#ifdef TRACKER_USE_OPENSSL
    if (!plaintext) {
        g_tls_ctx = SSL_CTX_new(TLS_client_method());
        const char *ca = getenv("TRACKER_MQTT_CA");
        if (!g_tls_ctx || !SSL_CTX_set_min_proto_version(g_tls_ctx,TLS1_2_VERSION) ||
            (ca ? SSL_CTX_load_verify_locations(g_tls_ctx,ca,NULL) : SSL_CTX_set_default_verify_paths(g_tls_ctx)) != 1) { mqtt_close(sock);return -1; }
        SSL_CTX_set_verify(g_tls_ctx,SSL_VERIFY_PEER,NULL);
        g_tls = SSL_new(g_tls_ctx);
        if (!g_tls || SSL_set_fd(g_tls,sock)!=1 || SSL_set_tlsext_host_name(g_tls,host)!=1 || SSL_set1_host(g_tls,host)!=1 || SSL_connect(g_tls)!=1 || SSL_get_verify_result(g_tls)!=X509_V_OK) { mqtt_close(sock);return -1; }
    }
#endif
    // MQTT 3.1.1 CONNECT with variable-length encoding and per-device credentials.
    uint8_t body[480]={0,4,'M','Q','T','T',4,0xC2,0,60};size_t body_len=10;
    const char *fields[]={client_id,g_imei,g_secret};
    for(size_t f=0;f<3;f++){size_t n=strlen(fields[f]);if(body_len+n+2>sizeof(body)){mqtt_close(sock);return -1;}body[body_len++]=(uint8_t)(n>>8);body[body_len++]=(uint8_t)n;memcpy(body+body_len,fields[f],n);body_len+=n;}
    uint8_t packet[512];int idx=0;packet[idx++]=0x10;size_t left=body_len;do{uint8_t v=left%128;left/=128;if(left)v|=128;packet[idx++]=v;}while(left);memcpy(packet+idx,body,body_len);idx+=(int)body_len;

    if (mqtt_io(sock, packet, (size_t)idx, true) != idx) {
        mqtt_close(sock);
        return -1;
    }

    // Read CONNACK
    uint8_t ack[4];
    if (mqtt_io(sock, ack, sizeof(ack), false) < 4 || ack[0] != 0x20 || ack[3] != 0x00) {
        mqtt_close(sock);
        return -1;
    }

    return sock;
}

static int mqtt_publish(int sock, const char *topic, const char *payload) {
    if (sock < 0) return -1;

    uint16_t topic_len = (uint16_t)strlen(topic);
    uint16_t payload_len = (uint16_t)strlen(payload);
    uint32_t rem_len = 2 + topic_len + payload_len;

    uint8_t header[5];
    int h_idx = 0;
    header[h_idx++] = 0x30; // PUBLISH QoS 0

    // Encode remaining length
    uint32_t x = rem_len;
    do {
        uint8_t encoded_byte = x % 128;
        x /= 128;
        if (x > 0) encoded_byte |= 128;
        header[h_idx++] = encoded_byte;
    } while (x > 0);

    if (mqtt_io(sock, header, (size_t)h_idx, true) != h_idx) return -1;

    uint8_t tlen[2] = {(uint8_t)(topic_len >> 8), (uint8_t)(topic_len & 0xFF)};
    if (mqtt_io(sock, tlen, 2, true) != 2) return -1;
    if (mqtt_io(sock, (void *)topic, topic_len, true) != (ssize_t)topic_len) return -1;
    if (mqtt_io(sock, (void *)payload, payload_len, true) != (ssize_t)payload_len) return -1;

    return 0;
}

// ============================================================
// Main Application Loop
// ============================================================

int main(int argc, char *argv[]) {
    const char *port = DEFAULT_TTY_PORT;
    const char *mqtt_host = DEFAULT_MQTT_HOST;
    int mqtt_port = DEFAULT_MQTT_PORT;
    int interval = DEFAULT_INTERVAL_SEC;

    for (int i = 1; i < argc; i++) {
        if (!strcmp(argv[i], "--port") && i + 1 < argc) port = argv[++i];
        else if (!strcmp(argv[i], "--host") && i + 1 < argc) mqtt_host = argv[++i];
        else if (!strcmp(argv[i], "--port-mqtt") && i + 1 < argc) mqtt_port = atoi(argv[++i]);
        else if (!strcmp(argv[i], "--interval") && i + 1 < argc) interval = atoi(argv[++i]);
    }

    if (interval < 1 || interval > 30) { fprintf(stderr,"Interval must be 1-30 seconds (MQTT keepalive 60s)\n"); return 1; }
    signal(SIGPIPE, SIG_IGN);
    signal(SIGINT, handle_signal);
    signal(SIGTERM, handle_signal);

    printf("========================================================\n");
    printf(" SimComTrack Autonomous Agent (SIM7670G QCX216)\n");
    printf(" Modem Serial Port: %s\n", port);
    printf(" Telemetry Backend: %s:%d\n", mqtt_host, mqtt_port);
    printf("========================================================\n\n");

    // 1. Open serial port
    g_serial_fd = open_serial(port);
    if (g_serial_fd < 0) {
        fprintf(stderr, "[-] Fatal: Cannot communicate with module at %s\n", port);
        return 1;
    }

    // 2. Query hardware IMEI for dynamic credentials
    printf("[*] Probing module for hardware IMEI credential...\n");
    for (int retry = 0; retry < 5; retry++) {
        if (query_imei(g_serial_fd, g_imei, sizeof(g_imei))) {
            break;
        }
        usleep(500000);
    }

    if (strlen(g_imei) == 0) {
        fprintf(stderr, "[-] No valid IMEI; refusing to publish under a shared fallback identity.\n");
        close(g_serial_fd);
        return 1;
    }

    const char *provisioned=getenv("TRACKER_DEVICE_SECRET");if(!provisioned||strlen(provisioned)<32||strlen(provisioned)>64||strspn(provisioned,"0123456789abcdefABCDEF")!=strlen(provisioned)){fprintf(stderr,"Set TRACKER_DEVICE_SECRET to the enrolled random hexadecimal telemetry key.\n");return 1;}snprintf(g_secret,sizeof(g_secret),"%s",provisioned);

    printf("[+] Hardware Credential Acquired:\n");
    printf("    • Device UUID (IMEI): %s\n", g_imei);
    // Never log telemetry credentials.

    // 3. Configure auto-start of modem subsystems
    configure_module(g_serial_fd);

    // 4. Connect to telemetry backend
    printf("\n[*] Connecting to MQTT telemetry broker at %s:%d...\n", mqtt_host, mqtt_port);
    char client_id[64];
    snprintf(client_id, sizeof(client_id), "tracker_%s", g_imei);
    g_mqtt_sock = mqtt_connect(mqtt_host, mqtt_port, client_id);
    if (g_mqtt_sock >= 0) {
        printf("[+] Connected to SimComTrack telemetry broker!\n");
    } else {
        printf("[!] MQTT broker connection failed (telemetry will log to stdout until connected).\n");
    }

    // 5. Main Telemetry Loop
    char topic[128];
    snprintf(topic, sizeof(topic), "devices/%s/telemetry", g_imei);

    printf("\n[+] Telemetry daemon initialized. Reporting every %ds...\n\n", interval);

    while (g_running) {
        gnss_fix_t fix = parse_gnss(g_serial_fd);
        int csq = get_csq(g_serial_fd);
        time_t now = time(NULL);

        char json_payload[512];
        int payload_length = snprintf(json_payload, sizeof(json_payload),
            "{"
            "\"deviceId\":\"%s\","
            "\"device_uuid\":\"%s\","
            "\"secret\":\"%s\","
            "\"latitude\":%.6f,"
            "\"longitude\":%.6f,"
            "\"lat\":%.6f,"
            "\"lng\":%.6f,"
            "\"speed\":%.1f,"
            "\"heading\":%.1f,"
            "\"altitude\":%.1f,"
            "\"satellites\":%d,"
            "\"battery\":100,"
            "\"csq\":%d,"
            "\"relay_cut\":%s,"
            "\"has_fix\":%s,"
            "\"timestamp\":%ld"
            "}",
            g_imei,
            g_imei,
            g_secret,
            fix.lat,
            fix.lng,
            fix.lat,
            fix.lng,
            fix.speed,
            fix.heading,
            fix.altitude,
            fix.satellites,
            csq,
            g_relay_cut ? "true" : "false",
            fix.has_fix ? "true" : "false",
            (long)now
        );

        if (payload_length < 0 || (size_t)payload_length >= sizeof(json_payload)) { fprintf(stderr,"Telemetry encoding exceeded its bound\n"); break; }
        printf("[TELEMETRY] prepared %zu bytes\n", strlen(json_payload));

        // Send via MQTT if connected, or attempt reconnect
        if (g_mqtt_sock >= 0) {
            if (mqtt_publish(g_mqtt_sock, topic, json_payload) != 0) {
                printf("[!] MQTT publish failed, closing socket for reconnect.\n");
                mqtt_close(g_mqtt_sock);
                g_mqtt_sock = -1;
            }
        } else {
            g_mqtt_sock = mqtt_connect(mqtt_host, mqtt_port, client_id);
        }

        // Sleep with graceful interruptibility
        for (int s = 0; s < interval && g_running; s++) {
            sleep(1);
        }
    }

    printf("\n[*] Shutting down daemon gracefully...\n");
    if (g_mqtt_sock >= 0) mqtt_close(g_mqtt_sock);
    if (g_serial_fd >= 0) close(g_serial_fd);

    printf("[+] Shutdown complete.\n");
    return 0;
}
