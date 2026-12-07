/**
 * @file simcom_api.h
 * @brief SIMCom OpenCPU C SDK Interface Definitions for Qualcomm QCX216 (SIM7670G)
 *
 * This header models the C APIs exposed by the SIMCom OpenCPU runtime on
 * RTOS-based Qualcomm/ASR modules.
 */

#ifndef SIMCOM_API_H
#define SIMCOM_API_H

#include <stdint.h>
#include <stdbool.h>
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

// ============================================================
// OS & Task Primitives (RTOS Wrapper)
// ============================================================

typedef void* s_task_handle_t;
typedef void (*s_task_func_t)(void *arg);

int simcom_task_create(s_task_handle_t *handle, const char *name, s_task_func_t entry, void *arg, uint32_t stack_size, uint8_t priority);
void simcom_task_sleep_ms(uint32_t ms);
uint32_t simcom_get_timestamp_ms(void);

// ============================================================
// Logging & Debug Console
// ============================================================

void simcom_log(const char *fmt, ...);

// ============================================================
// GPIO Control
// ============================================================

typedef enum {
    SC_GPIO_DIR_INPUT = 0,
    SC_GPIO_DIR_OUTPUT = 1
} sc_gpio_dir_t;

typedef enum {
    SC_GPIO_PULL_NONE = 0,
    SC_GPIO_PULL_UP = 1,
    SC_GPIO_PULL_DOWN = 2
} sc_gpio_pull_t;

int simcom_gpio_config(uint8_t pin, sc_gpio_dir_t dir, sc_gpio_pull_t pull);
int simcom_gpio_set_level(uint8_t pin, uint8_t level);
int simcom_gpio_get_level(uint8_t pin);

// ============================================================
// Cellular Network & SIM Services
// ============================================================

typedef enum {
    SC_NET_STATUS_DISCONNECTED = 0,
    SC_NET_STATUS_SEARCHING = 1,
    SC_NET_STATUS_REGISTERED_HOME = 2,
    SC_NET_STATUS_REGISTERED_ROAMING = 3
} sc_net_status_t;

typedef struct {
    int csq;               // RSSI 0-31, 99=unknown
    int ber;
    sc_net_status_t status;
    char ip_addr[32];
    char imei[20];
} sc_cellular_info_t;

int simcom_cellular_get_info(sc_cellular_info_t *info);
int simcom_cellular_pdp_activate(const char *apn, const char *user, const char *pass);
bool simcom_cellular_is_pdp_active(void);

// ============================================================
// GNSS / GPS Subsystem
// ============================================================

typedef struct {
    bool has_fix;
    double latitude;
    double longitude;
    float altitude_m;
    float speed_kmh;
    float heading_deg;
    uint8_t satellites;
    char utc_time[32];
} sc_gnss_data_t;

int simcom_gnss_power_on(void);
int simcom_gnss_power_off(void);
int simcom_gnss_get_data(sc_gnss_data_t *gnss);

// ============================================================
// MQTT Client Subsystem
// ============================================================

typedef void (*sc_mqtt_msg_cb_t)(const char *topic, const uint8_t *payload, size_t len);

typedef struct {
    const char *host;
    uint16_t port;
    const char *client_id;
    const char *username;
    const char *password;
    uint16_t keepalive_sec;
    sc_mqtt_msg_cb_t message_cb;
} sc_mqtt_config_t;

int simcom_mqtt_init(const sc_mqtt_config_t *cfg);
int simcom_mqtt_connect(void);
int simcom_mqtt_disconnect(void);
int simcom_mqtt_publish(const char *topic, const char *payload, uint8_t qos, bool retain);
int simcom_mqtt_subscribe(const char *topic, uint8_t qos);

#ifdef __cplusplus
}
#endif

#endif // SIMCOM_API_H
