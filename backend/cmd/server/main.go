package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/bcrypt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"simcomtrack/backend/internal/broker"
	"simcomtrack/backend/internal/config"
	"simcomtrack/backend/internal/database"
	"simcomtrack/backend/internal/handlers"
	"simcomtrack/backend/internal/middleware"
	"simcomtrack/backend/internal/models"
	mqttService "simcomtrack/backend/internal/mqtt"
	"simcomtrack/backend/internal/sms"
	wsHub "simcomtrack/backend/internal/websocket"
)

func main() {
	log.Println("Initializing SIMCOMTRACK Real Telemetry Gateway...")

	cfg := config.LoadConfig()
	if e := middleware.ConfigureTrustedProxies(os.Getenv("TRUSTED_PROXY_CIDRS")); e != nil {
		log.Fatal(e)
	}

	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	storage, err := database.NewStorage(cfg)
	if err != nil {
		log.Fatalf("Database initialization failed: %v", err)
	}
	defer storage.Close()
	// Explicit administrator bootstrap, never seeded demo credentials.
	if email := os.Getenv("ADMIN_EMAIL"); email != "" {
		if password := os.Getenv("ADMIN_PASSWORD"); len(password) >= 12 {
			if _, e := storage.GetUserByEmail(email); e != nil {
				hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
				if e != nil {
					log.Fatal(e)
				}
				var bootstrap *models.User
				if bootstrap, e = storage.CreateUser(email, string(hash), "Administrator", "admin"); e != nil {
					log.Fatal(e)
				}
				if e = storage.SetUserActive(bootstrap.ID, true); e != nil {
					log.Fatal(e)
				}
			}
		}
	}
	if cfg.EnableEmbeddedBroker {
		b, e := broker.StartBroker(cfg, storage)
		if e != nil {
			log.Fatal(e)
		}
		defer b.Close()
	}
	// Initialize Embedded TextSMS Client
	smsClient := sms.NewTextSMSClient(cfg.SMSApiKey, cfg.SMSPartnerID, cfg.SMSSenderID)

	// Initialize WebSocket Hub & Run worker loop
	hub := wsHub.NewHub()
	hub.ResolveDevice = func(msg models.WSMessage) func(*wsHub.Client) bool {
		d, e := storage.GetDeviceByUUID(msg.DeviceID)
		if e != nil {
			return func(*wsHub.Client) bool { return false }
		}
		var since *time.Time
		if d.OwnerID != nil {
			since, e = storage.OwnedSince(d.ID)
		}
		return func(c *wsHub.Client) bool {
			if c.Role == "admin" {
				return true
			}
			if msg.Type != "TELEMETRY_UPDATE" {
				return d.OwnerID != nil && *d.OwnerID == c.UserID
			}
			data, ok := msg.Data.(map[string]interface{})
			if !ok {
				return false
			}
			received, ok := data["receivedAt"].(time.Time)
			return ok && e == nil && since != nil && d.OwnerID != nil && *d.OwnerID == c.UserID && !received.Before(*since) && !time.Unix(msg.Timestamp, 0).Before(since.Truncate(time.Second))
		}
	}
	go hub.Run()

	// Initialize Real Hardware MQTT Service
	mqtt := mqttService.NewMQTTService(cfg, storage, hub)
	defer mqtt.Close()
	defer hub.Close()

	// Handlers
	authH := handlers.NewAuthHandler(cfg, storage, smsClient, hub)
	trackerH := handlers.NewTrackerHandler(storage, mqtt)
	telemetryH := handlers.NewTelemetryHandler(storage, mqtt)

	if authH.Mailer() != nil {
		trackerH.SetMailer(authH.Mailer())
		telemetryH.SetMailer(authH.Mailer())
	}

	mux := http.NewServeMux()

	// Middleware wrappers
	authenticate := middleware.AuthMiddleware(cfg, storage)
	authMw := func(handler http.Handler) http.Handler {
		return authenticate(middleware.AuditMutations(storage, handler))
	}
	adminMw := func(h http.Handler) http.Handler {
		return authMw(middleware.AdminOnlyMiddleware(h))
	}

	// Rate limiting wrappers
	rlLogin := middleware.RateLimitMiddleware(10, 1*time.Minute)
	rlMFA := middleware.RateLimitMiddleware(6, 5*time.Minute)
	rlForgot := middleware.RateLimitMiddleware(4, 15*time.Minute)

	// Public Routes: Authentication, Activation & Registration (Rate Limited)
	mux.Handle("POST /activate", rlMFA(http.HandlerFunc(authH.ActivateAccountLink)))
	mux.Handle("GET /activate", http.HandlerFunc(authH.ActivateAccountLink))
	mux.Handle("GET /api/v1/auth/activate", http.HandlerFunc(authH.ActivateAccountLink))
	mux.Handle("POST /api/v1/auth/activate", rlMFA(http.HandlerFunc(enableCORS(authH.ActivateAccount))))
	mux.Handle("POST /api/v1/auth/resend-activation", rlForgot(http.HandlerFunc(enableCORS(authH.ResendActivation))))
	mux.Handle("POST /api/v1/auth/register", rlLogin(http.HandlerFunc(enableCORS(authH.Register))))
	mux.Handle("POST /api/v1/auth/login", rlLogin(http.HandlerFunc(enableCORS(authH.Login))))
	mux.Handle("POST /api/v1/auth/mfa/verify", rlMFA(http.HandlerFunc(enableCORS(authH.MFAVerify))))
	mux.Handle("POST /api/v1/auth/mfa/resend", rlMFA(http.HandlerFunc(enableCORS(authH.ResendOTP))))
	mux.Handle("POST /api/v1/auth/google", rlLogin(http.HandlerFunc(enableCORS(authH.GoogleLogin))))
	mux.Handle("POST /api/v1/auth/password/forgot", rlForgot(http.HandlerFunc(enableCORS(authH.ForgotPassword))))
	mux.Handle("POST /api/v1/auth/password/reset", rlMFA(http.HandlerFunc(enableCORS(authH.ResetPassword))))

	// Protected Routes: App Unlock PIN
	mux.Handle("POST /api/v1/auth/pin/setup", authMw(http.HandlerFunc(enableCORS(authH.SetupPIN))))
	mux.Handle("POST /api/v1/auth/pin/verify", authMw(http.HandlerFunc(enableCORS(authH.VerifyPIN))))

	// Telemetry ingest
	mux.HandleFunc("POST /api/v1/telemetry/ingest", enableCORS(telemetryH.IngestHTTP))
	mux.HandleFunc("POST /api/v1/telemetry/ack", telemetryH.Acknowledge)
	mux.Handle("GET /api/v1/trackers/{id}/commands", authMw(http.HandlerFunc(trackerH.Commands)))
	mux.Handle("POST /api/v1/trackers/{id}/commands", authMw(http.HandlerFunc(trackerH.RequestLock)))
	mux.Handle("PUT /api/v1/admin/devices/{id}/capabilities", adminMw(http.HandlerFunc(trackerH.SetCapabilities)))

	// Protected Routes: User Management
	mux.Handle("GET /api/v1/admin/metrics", adminMw(http.HandlerFunc(middleware.Metrics)))
	mux.Handle("GET /api/v1/admin/audit", adminMw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		before := time.Time{}
		if raw := r.URL.Query().Get("before"); raw != "" {
			var e error
			before, e = time.Parse(time.RFC3339Nano, raw)
			if e != nil {
				handlers.Error(w, `{"error":"Invalid audit cursor"}`, 422)
				return
			}
		}
		events, e := storage.AuditPage(before, 100)
		if e != nil {
			handlers.Error(w, `{"error":"Audit unavailable"}`, 503)
			return
		}
		json.NewEncoder(w).Encode(events)
	})))
	mux.Handle("GET /api/v1/auth/me", authMw(http.HandlerFunc(enableCORS(authH.Me))))
	mux.Handle("GET /api/v1/users", authMw(http.HandlerFunc(enableCORS(authH.ListUsers))))

	// Protected Routes: Admin Hardware Enrollment & Inventory Management
	mux.Handle("POST /api/v1/admin/devices", adminMw(http.HandlerFunc(enableCORS(trackerH.EnrollDevice))))
	mux.Handle("GET /api/v1/admin/devices", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminListDevices))))
	mux.Handle("POST /api/v1/admin/devices/{id}/assign", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminAssignDevice))))
	mux.Handle("POST /api/v1/admin/devices/{id}/unassign", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminUnassignDevice))))
	mux.Handle("PUT /api/v1/admin/devices/{id}", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminUpdateTracker))))
	mux.Handle("DELETE /api/v1/admin/devices/{id}", adminMw(http.HandlerFunc(enableCORS(trackerH.DeleteTracker))))
	mux.Handle("POST /api/v1/admin/devices/{id}/lock", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminSetLock))))
	mux.Handle("DELETE /api/v1/admin/devices/{id}/history", adminMw(http.HandlerFunc(enableCORS(trackerH.AdminPurgeHistory))))

	// Protected Routes: Admin User Management
	mux.Handle("POST /api/v1/admin/users", adminMw(http.HandlerFunc(enableCORS(authH.AdminCreateUser))))
	mux.Handle("PUT /api/v1/admin/users/{id}", adminMw(http.HandlerFunc(enableCORS(authH.AdminUpdateUser))))
	mux.Handle("POST /api/v1/admin/users/{id}/password", adminMw(http.HandlerFunc(enableCORS(authH.AdminResetPassword))))
	mux.Handle("DELETE /api/v1/admin/users/{id}", adminMw(http.HandlerFunc(enableCORS(authH.AdminDeleteUser))))
	mux.Handle("POST /api/v1/admin/users/{id}/sessions/revoke", adminMw(http.HandlerFunc(enableCORS(authH.AdminRevokeSessions))))

	// Protected Routes: Laptop Trackers (User-bound view)
	mux.Handle("GET /api/v1/trackers", authMw(http.HandlerFunc(enableCORS(trackerH.ListTrackers))))
	mux.Handle("POST /api/v1/trackers", authMw(http.HandlerFunc(enableCORS(trackerH.RegisterTracker))))
	mux.Handle("PUT /api/v1/trackers/{id}", authMw(http.HandlerFunc(enableCORS(trackerH.UpdateTracker))))
	mux.Handle("DELETE /api/v1/trackers/{id}", authMw(http.HandlerFunc(enableCORS(trackerH.DeleteTracker))))
	mux.Handle("GET /api/v1/trackers/{id}/history", authMw(http.HandlerFunc(enableCORS(telemetryH.GetHistory))))

	// Protected Routes: User - Tracker Binding (Strictly against enrolled inventory)
	mux.Handle("POST /api/v1/trackers/bind", authMw(http.HandlerFunc(enableCORS(trackerH.BindTracker))))
	mux.Handle("POST /api/v1/trackers/{id}/bind", authMw(http.HandlerFunc(enableCORS(trackerH.BindTracker))))
	mux.Handle("POST /api/v1/trackers/{id}/unbind", authMw(http.HandlerFunc(enableCORS(trackerH.UnbindTracker))))
	mux.Handle("POST /api/v1/trackers/claim", authMw(http.HandlerFunc(enableCORS(trackerH.ClaimDevice))))
	mux.Handle("POST /api/v1/trackers/{id}/transfer", authMw(http.HandlerFunc(enableCORS(trackerH.GenerateTransferToken))))
	mux.Handle("POST /api/v1/trackers/{id}/release", authMw(http.HandlerFunc(enableCORS(trackerH.FactoryRelease))))

	mux.Handle("POST /api/v1/auth/refresh", rlLogin(http.HandlerFunc(authH.Refresh)))
	mux.Handle("POST /api/v1/auth/logout", authMw(http.HandlerFunc(authH.Logout)))
	mux.Handle("GET /api/v1/auth/sessions", authMw(http.HandlerFunc(authH.Sessions)))
	mux.Handle("DELETE /api/v1/auth/sessions/{id}", authMw(http.HandlerFunc(authH.RevokeSession)))
	mux.Handle("POST /api/v1/auth/ws-ticket", authMw(http.HandlerFunc(authH.WSTicket)))
	mux.Handle("POST /api/v1/admin/devices/{id}/pairing", adminMw(http.HandlerFunc(trackerH.IssuePairing)))
	mux.Handle("DELETE /api/v1/trackers/{id}/transfer", authMw(http.HandlerFunc(trackerH.CancelTransfer)))
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && !config.AllowedOrigin(origin, cfg.CORSAllowedOrigins) {
			handlers.Error(w, `{"error":"Origin denied"}`, 403)
			return
		}
		raw := handlers.ConsumeWSTicket(r.URL.Query().Get("ticket"))
		user, role, session, e := middleware.ValidateToken(cfg, storage, raw)
		if e != nil {
			handlers.Error(w, `{"error":"Session expired"}`, 401)
			return
		}
		var lastChecked atomic.Int64
		lastChecked.Store(time.Now().Unix())
		wsHub.ServeWS(hub, w, r, user, session, role, func() bool {
			now := time.Now().Unix()
			if now-lastChecked.Load() < 5 {
				return true
			}
			_, currentRole, _, e := middleware.ValidateToken(cfg, storage, raw)
			if e != nil || currentRole != role {
				return false
			}
			lastChecked.Store(now)
			return true
		})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if storage.Ready() != nil || !mqtt.Connected() {
			handlers.Error(w, `{"error":"Dependencies unavailable"}`, 503)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})
	// Healthcheck endpoint
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"UP","system":"SIMCOMTRACK"}`))
	})

	serverAddr := fmt.Sprintf(":%s", cfg.Port)
	log.Printf("SIMCOMTRACK Production Gateway listening on http://0.0.0.0:%s", cfg.Port)

	server := &http.Server{Addr: serverAddr, Handler: middleware.Observe(corsMiddleware(prefixHandler(mux), cfg.CORSAllowedOrigins)), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	maintenanceCtx, stopMaintenance := context.WithCancel(context.Background())
	defer stopMaintenance()
	retentionDays := 90
	auditDays := 365
	if raw := os.Getenv("LOCATION_RETENTION_DAYS"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 {
			log.Fatal("LOCATION_RETENTION_DAYS must be positive")
		}
		retentionDays = n
	}
	if raw := os.Getenv("AUDIT_RETENTION_DAYS"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 {
			log.Fatal("AUDIT_RETENTION_DAYS must be positive")
		}
		auditDays = n
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-maintenanceCtx.Done():
				return
			case <-ticker.C:
				if e := storage.Maintain(time.Now().AddDate(0, 0, -retentionDays), time.Now().AddDate(0, 0, -auditDays)); e != nil {
					log.Print("Retention maintenance failed")
				}
			}
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-stop
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	if e := server.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
}
func enableCORS(fn http.HandlerFunc) http.HandlerFunc { return fn }
func corsMiddleware(next http.Handler, allow string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		// Privacy headers can make a browser form's Origin opaque. This one public
		// route uses only a one-use bearer proof and never ambient session authority.
		activationForm := r.Method == "POST" && (r.URL.Path == "/activate" || r.URL.Path == "/track/activate") && origin == "null"
		if origin != "" && !activationForm {
			if !config.AllowedOrigin(origin, allow) {
				handlers.Error(w, `{"error":"Origin denied"}`, 403)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization,X-Simcomtrack-Client")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 65536)
		defer func() {
			if recover() != nil {
				handlers.Error(w, `{"error":"Unexpected server error"}`, 500)
			}
		}()
		if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" && r.URL.Path != "/ws" && !middleware.GlobalRateLimiter.Allow("request:"+middleware.GetClientIP(r), 600, time.Minute) {
			handlers.Error(w, `{"error":"Too many requests"}`, 429)
			return
		}
		if strings.Contains(r.URL.Path, "/pin/") || strings.Contains(r.URL.Path, "/bind") || strings.Contains(r.URL.Path, "/claim") {
			if !middleware.GlobalRateLimiter.Allow("sensitive:"+middleware.GetUserIDFromContext(r.Context())+middleware.GetClientIP(r), 12, 5*time.Minute) {
				handlers.Error(w, `{"error":"Too many attempts"}`, 429)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Both root and /track hosting share the same API and cookie scope.
func prefixHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/track/api/") || r.URL.Path == "/track/ws" {
			copy := r.Clone(r.Context())
			urlCopy := *r.URL
			urlCopy.Path = strings.TrimPrefix(r.URL.Path, "/track")
			copy.URL = &urlCopy
			next.ServeHTTP(w, copy)
			r.Pattern = copy.Pattern
			return
		}
		next.ServeHTTP(w, r)
	})
}
