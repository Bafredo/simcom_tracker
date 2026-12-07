package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"simcomtrack/backend/internal/email"
	"strings"
)

type Config struct {
	PublicAppURL                                                                                                                                                                                                                                                  string
	ResendAPIKey, ResendFrom                                                                                                                                                                                                                                      string
	SMTPHost, SMTPPort, SMTPUsername, SMTPPassword, SMTPFrom, SMTPTLSMode                                                                                                                                                                                         string
	MQTTStoragePath                                                                                                                                                                                                                                               string
	Port, DBHost, DBPort, DBUser, DBPassword, DBName, DBSSLMode, RedisAddr, MQTTBroker, MQTTBindAddr, JWTSecret, SMSApiKey, SMSPartnerID, SMSSenderID, CORSAllowedOrigins, GoogleClientID, MQTTUsername, MQTTPassword, MQTTTLSCert, MQTTTLSKey, MQTTTLSServerName string
	EnableHardwareCommands, EnableEmbeddedBroker, UseInMemory, Production                                                                                                                                                                                         bool
}

func LoadConfig() *Config {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		x := make([]byte, 32)
		if _, e := rand.Read(x); e != nil {
			panic(e)
		}
		secret = hex.EncodeToString(x)
	}
	return &Config{PublicAppURL: getEnv("PUBLIC_APP_URL", "http://localhost:5173"), ResendAPIKey: os.Getenv("RESEND_API_KEY"), ResendFrom: getEnv("RESEND_FROM", "SIMCOMTRACK <info@rupra.co.ke>"), SMTPHost: os.Getenv("SMTP_HOST"), SMTPPort: getEnv("SMTP_PORT", "587"), SMTPUsername: os.Getenv("SMTP_USERNAME"), SMTPPassword: os.Getenv("SMTP_PASSWORD"), SMTPFrom: os.Getenv("SMTP_FROM"), SMTPTLSMode: getEnv("SMTP_TLS_MODE", "starttls"), MQTTStoragePath: os.Getenv("MQTT_STORAGE_PATH"), EnableHardwareCommands: getEnv("ENABLE_HARDWARE_COMMANDS", "false") == "true", Port: getEnv("PORT", "8080"), DBHost: getEnv("DB_HOST", "localhost"), DBPort: getEnv("DB_PORT", "5432"), DBUser: getEnv("DB_USER", "simcomtrack"), DBPassword: os.Getenv("DB_PASSWORD"), DBName: getEnv("DB_NAME", "simcomtrack"), DBSSLMode: getEnv("DB_SSL_MODE", "disable"), MQTTBroker: getEnv("MQTT_BROKER", "tcp://localhost:2354"), MQTTBindAddr: getEnv("MQTT_BIND_ADDR", ":2354"), EnableEmbeddedBroker: getEnv("ENABLE_EMBEDDED_BROKER", "true") == "true", JWTSecret: secret, SMSApiKey: os.Getenv("SMS_API_KEY"), SMSPartnerID: os.Getenv("SMS_PARTNER_ID"), SMSSenderID: getEnv("SMS_SENDER_ID", "TextSMS"), CORSAllowedOrigins: getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173"), UseInMemory: getEnv("USE_IN_MEMORY", "false") == "true", Production: getEnv("APP_ENV", "development") == "production", GoogleClientID: os.Getenv("GOOGLE_CLIENT_ID"), MQTTUsername: getEnv("MQTT_USERNAME", "gateway"), MQTTPassword: os.Getenv("MQTT_PASSWORD"), MQTTTLSCert: os.Getenv("MQTT_TLS_CERT"), MQTTTLSKey: os.Getenv("MQTT_TLS_KEY"), MQTTTLSServerName: os.Getenv("MQTT_TLS_SERVER_NAME")}
}
func (c *Config) Validate() error {
	if c.PublicAppURL != "" {
		u, e := url.Parse(c.PublicAppURL)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("PUBLIC_APP_URL must be an HTTP(S) application URL without credentials, query or fragment")
		}
	}
	if c.ResendAPIKey != "" && c.SMTPHost != "" {
		return fmt.Errorf("configure either Resend or SMTP, not both")
	}

	if c.ResendAPIKey != "" {
		mailer := email.NewResendMailer(c.ResendAPIKey, c.ResendFrom)
		if e := mailer.Validate(); e != nil {
			return e
		}
	} else if c.SMTPHost != "" {
		sender := email.SMTP{Host: c.SMTPHost, Port: c.SMTPPort, Username: c.SMTPUsername, Password: c.SMTPPassword, From: c.SMTPFrom, Mode: c.SMTPTLSMode}
		if e := sender.Validate(); e != nil {
			return e
		}
	}
	if c.Production {
		u, e := url.Parse(c.PublicAppURL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("production requires PUBLIC_APP_URL with an HTTPS origin and optional application path")
		}
		if len(os.Getenv("JWT_SECRET")) < 32 || strings.Contains(c.JWTSecret, "simcomtrack_jwt") {
			return fmt.Errorf("production requires a unique JWT_SECRET of at least 32 characters")
		}
		if c.UseInMemory || c.DBPassword == "" {
			return fmt.Errorf("production requires persistent database credentials")
		}
		if !strings.HasPrefix(c.MQTTBroker, "ssl://") && !strings.HasPrefix(c.MQTTBroker, "tls://") {
			return fmt.Errorf("production MQTT connection requires TLS")
		}
		if c.CORSAllowedOrigins == "*" {
			return fmt.Errorf("production requires explicit CORS origins")
		}
		if c.EnableEmbeddedBroker && c.MQTTStoragePath == "" {
			return fmt.Errorf("production embedded MQTT requires MQTT_STORAGE_PATH on persistent storage")
		}
		if c.EnableEmbeddedBroker && (c.MQTTTLSCert == "" || c.MQTTTLSKey == "") {
			return fmt.Errorf("production embedded MQTT requires TLS certificate and key")
		}
	}
	if c.EnableEmbeddedBroker && len(c.MQTTPassword) < 24 {
		return fmt.Errorf("embedded MQTT requires MQTT_PASSWORD of at least 24 characters")
	}
	return nil
}
func (c *Config) GetDSN() string {
	u := &url.URL{Scheme: "postgres", Host: c.DBHost + ":" + c.DBPort, Path: c.DBName, User: url.UserPassword(c.DBUser, c.DBPassword)}
	q := u.Query()
	q.Set("sslmode", c.DBSSLMode)
	q.Set("connect_timeout", "5")
	q.Set("options", "-c statement_timeout=10000 -c lock_timeout=5000")
	u.RawQuery = q.Encode()
	return u.String()
}
func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func AllowedOrigin(origin, allowed string) bool {
	for _, v := range strings.Split(allowed, ",") {
		if strings.TrimSpace(v) == origin {
			return true
		}
	}
	return false
}
