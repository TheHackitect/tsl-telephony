package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/config"
	"github.com/TheHackitect/tsl-telephony/server/internal/dispatcher"
	"github.com/TheHackitect/tsl-telephony/server/internal/mailer"
	"github.com/TheHackitect/tsl-telephony/server/internal/realtime"
	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	"github.com/TheHackitect/tsl-telephony/server/internal/storage"
	"github.com/TheHackitect/tsl-telephony/server/webdist"
)

type ctxKey string

const (
	ctxClaimsKey  ctxKey = "claims"
	ctxAPIKeyKey  ctxKey = "apikey"
	ctxGatewayKey ctxKey = "gateway"
)

type Server struct {
	cfg            *config.Config
	store          *storage.Store
	box            *security.SecretBox
	tokens         *security.TokenManager
	nonces         *security.NonceCache
	limiter        *security.RateLimiter
	authLimit      *security.RateLimiter
	keyLimit       *security.RateLimiter
	hub            *realtime.Hub
	dispatch       *dispatcher.Dispatcher
	startedAt      time.Time
	mux            *http.ServeMux
	updateCacheMu  sync.Mutex
	updateCache    map[string]any
	updateCachedAt time.Time
}

func NewServer(cfg *config.Config, store *storage.Store) (*Server, error) {
	box, err := security.NewSecretBox(cfg.EncKeyHex)
	if err != nil {
		return nil, err
	}
	hub := realtime.NewHub()
	s := &Server{
		cfg:       cfg,
		store:     store,
		box:       box,
		tokens:    security.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTLMin, cfg.RefreshTokenTTLDays),
		nonces:    security.NewNonceCache(5 * time.Minute),
		limiter:   security.NewRateLimiter(cfg.RateLimitRPM),
		authLimit: security.NewRateLimiter(30),
		keyLimit:  security.NewRateLimiter(60),
		hub:       hub,
		dispatch:  dispatcher.New(store, hub, box),
		startedAt: time.Now().UTC(),
		mux:       http.NewServeMux(),
	}
	s.bootstrapInitialAdmin()
	s.registerRoutes()
	return s, nil
}

func (s *Server) bootstrapInitialAdmin() {
	n, err := s.store.UserCount()
	if err != nil || n > 0 {
		return
	}
	if s.cfg.BootstrapAdminEmail != "" && s.cfg.BootstrapAdminPass != "" {
		if hash, err := security.HashPassword(s.cfg.BootstrapAdminPass); err == nil {
			if u, err := s.store.CreateUser(s.cfg.BootstrapAdminEmail, s.cfg.BootstrapAdminName, hash, "super_admin"); err == nil {
				_ = s.store.AppendAudit(u.ID, u.Email, u.Role, "auth.bootstrap_admin", "user", u.ID, "localhost", nil)
			}
		}
	}
}

func (s *Server) Handler() http.Handler {
	return s.securityHeaders(s.cors(s.rateLimitMiddleware(s.mux)))
}

func (s *Server) registerRoutes() {
	// Health, Updates, Official Docs (OpenAPI / PDF / Markdown) & Auth
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/updates/latest", s.handleLatestRelease)
	s.mux.HandleFunc("GET /api/v1/docs/catalog", s.handleDocsCatalog)
	s.mux.HandleFunc("GET /api/v1/docs/openapi.json", s.handleDocsOpenAPI)
	s.mux.HandleFunc("GET /api/v1/docs/pdf", s.handleDocsPDF)
	s.mux.HandleFunc("GET /api/v1/docs/markdown", s.handleDocsMarkdown)
	s.mux.HandleFunc("GET /api/v1/auth/setup-status", s.handleSetupStatus)
	s.mux.HandleFunc("POST /api/v1/auth/setup", s.handleInitialSetup)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/verify-otp", s.handleVerifyOTP)
	s.mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefresh)
	s.mux.HandleFunc("POST /api/v1/auth/password-reset/request", s.handlePasswordResetRequest)
	s.mux.HandleFunc("POST /api/v1/auth/password-reset/confirm", s.handlePasswordResetConfirm)

	s.mux.Handle("POST /api/v1/auth/logout", s.requireAdmin("viewer", s.handleLogout))
	s.mux.Handle("GET /api/v1/auth/me", s.requireAdmin("viewer", s.handleMe))
	s.mux.Handle("PUT /api/v1/auth/me/mfa", s.requireAdmin("viewer", s.handleToggleMyMFA))
	s.mux.Handle("PUT /api/v1/auth/me/password", s.requireAdmin("viewer", s.handleChangeMyPassword))

	// Pools & Phone Gateway Fleet Management
	s.mux.Handle("GET /api/v1/pools", s.requireAdminOrKey("devices:read", s.handleListPools))
	s.mux.Handle("POST /api/v1/pools", s.requireAdmin("admin", s.handleCreatePool))
	s.mux.Handle("DELETE /api/v1/pools/{id}", s.requireAdmin("admin", s.handleDeletePool))

	s.mux.Handle("GET /api/v1/gateway-tokens", s.requireAdmin("admin", s.handleListGatewayTokens))
	s.mux.Handle("POST /api/v1/gateway-tokens", s.requireAdmin("admin", s.handleCreateGatewayToken))
	s.mux.Handle("DELETE /api/v1/gateway-tokens/{token}", s.requireAdmin("admin", s.handleRevokeGatewayToken))

	s.mux.Handle("GET /api/v1/gateways", s.requireAdminOrKey("devices:read", s.handleListGateways))
	s.mux.Handle("PATCH /api/v1/gateways/{id}", s.requireAdmin("admin", s.handleUpdateGateway))
	s.mux.Handle("DELETE /api/v1/gateways/{id}", s.requireAdmin("admin", s.handleDeleteGateway))
	s.mux.Handle("PATCH /api/v1/sims/{id}", s.requireAdmin("admin", s.handleUpdateSIM))

	// Developer API Keys & Usage
	s.mux.Handle("GET /api/v1/api-keys", s.requireAdmin("admin", s.handleListAPIKeys))
	s.mux.Handle("POST /api/v1/api-keys", s.requireAdmin("admin", s.handleCreateAPIKey))
	s.mux.Handle("POST /api/v1/api-keys/{id}/revoke", s.requireAdmin("admin", s.handleRevokeAPIKey))
	s.mux.Handle("DELETE /api/v1/api-keys/{id}", s.requireAdmin("super_admin", s.handleDeleteAPIKey))

	// Developer & Admin Core Messaging / OTP / Bulk / Conversation APIs
	s.mux.Handle("POST /api/v1/sms/send", s.requireAdminOrKey("sms:send", s.handleSendSMS))
	s.mux.Handle("POST /api/v1/otp/send", s.requireAdminOrKey("otp:manage", s.handleSendOTP))
	s.mux.Handle("POST /api/v1/otp/verify", s.requireAdminOrKey("otp:manage", s.handleVerifyManagedOTP))
	s.mux.Handle("POST /api/v1/sms/bulk", s.requireAdminOrKey("bulk:send", s.handleSendBulk))
	s.mux.Handle("GET /api/v1/messages", s.requireAdminOrKey("conversations:read", s.handleListMessages))
	s.mux.Handle("GET /api/v1/messages/{id}", s.requireAdminOrKey("conversations:read", s.handleGetMessage))

	s.mux.Handle("GET /api/v1/campaigns", s.requireAdminOrKey("bulk:send", s.handleListCampaigns))
	s.mux.Handle("GET /api/v1/campaigns/{id}", s.requireAdminOrKey("bulk:send", s.handleGetCampaign))
	s.mux.Handle("POST /api/v1/campaigns/{id}/status", s.requireAdmin("developer", s.handleCampaignStatus))

	s.mux.Handle("GET /api/v1/conversations", s.requireAdminOrKey("conversations:read", s.handleListConversations))
	s.mux.Handle("GET /api/v1/conversations/{id}/messages", s.requireAdminOrKey("conversations:read", s.handleConversationMessages))
	s.mux.Handle("POST /api/v1/conversations/{id}/reply", s.requireAdminOrKey("conversations:reply", s.handleConversationReply))
	s.mux.Handle("PATCH /api/v1/conversations/{id}", s.requireAdminOrKey("conversations:reply", s.handleUpdateConversation))

	s.mux.Handle("GET /api/v1/suppression", s.requireAdminOrKey("conversations:read", s.handleListSuppressions))
	s.mux.Handle("POST /api/v1/suppression", s.requireAdmin("developer", s.handleAddSuppression))
	s.mux.Handle("DELETE /api/v1/suppression/{phone}", s.requireAdmin("developer", s.handleRemoveSuppression))

	s.mux.Handle("GET /api/v1/webhooks", s.requireAdmin("admin", s.handleListWebhooks))
	s.mux.Handle("POST /api/v1/webhooks", s.requireAdmin("admin", s.handleCreateWebhook))
	s.mux.Handle("DELETE /api/v1/webhooks/{id}", s.requireAdmin("admin", s.handleDeleteWebhook))

	s.mux.Handle("GET /api/v1/analytics/summary", s.requireAdmin("viewer", s.handleAnalyticsSummary))

	// Users, SMTP & Hash-Chained Audit
	s.mux.Handle("GET /api/v1/users", s.requireAdmin("admin", s.handleListUsers))
	s.mux.Handle("POST /api/v1/users", s.requireAdmin("super_admin", s.handleCreateUser))
	s.mux.Handle("DELETE /api/v1/users/{id}", s.requireAdmin("super_admin", s.handleDeleteUser))
	s.mux.Handle("GET /api/v1/settings/smtp", s.requireAdmin("admin", s.handleGetSMTP))
	s.mux.Handle("PUT /api/v1/settings/smtp", s.requireAdmin("super_admin", s.handleUpdateSMTP))
	s.mux.Handle("POST /api/v1/settings/smtp/test", s.requireAdmin("super_admin", s.handleTestSMTP))
	s.mux.Handle("GET /api/v1/audit", s.requireAdmin("admin", s.handleListAudit))
	s.mux.Handle("GET /api/v1/audit/verify", s.requireAdmin("admin", s.handleVerifyAudit))

	// Android Phone Gateway Enrollment & Real-Time WebSockets
	s.mux.HandleFunc("POST /api/v1/gateway/enroll", s.handleGatewayEnroll)
	s.mux.Handle("POST /api/v1/gateway/sync", s.requireGatewayAuth(s.handleGatewaySync))
	s.mux.HandleFunc("GET /ws/gateway", s.handleGatewayWS)
	s.mux.HandleFunc("GET /ws/admin", s.handleAdminWS)

	// Embedded Web Admin Portal & Dynamic API Docs SPA
	if dist, err := webdist.DistFS(); err == nil {
		s.mux.Handle("/", spaFileServer(dist))
	}
}

func spaFileServer(root fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws/") {
			http.NotFound(w, r)
			return
		}
		clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}
		if f, err := root.Open(clean); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		idx, err := fs.ReadFile(root, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(idx)
	})
}

var roleRank = map[string]int{
	"viewer":      1,
	"developer":   2,
	"admin":       3,
	"super_admin": 4,
}

func (s *Server) requireAdmin(minRole string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		claims, err := s.tokens.ParseAccessToken(strings.TrimPrefix(auth, "Bearer "))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}
		u, err := s.store.GetUserByID(claims.UserID)
		if err != nil || !u.Active {
			writeError(w, http.StatusUnauthorized, "account inactive")
			return
		}
		if roleRank[u.Role] < roleRank[minRole] {
			writeError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		claims.Role = u.Role
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxClaimsKey, claims)))
	})
}

// requireAdminOrKey authenticates EITHER a Scoped Developer API Key (`X-API-Key` / `Bearer tsl_tel_...`)
// OR an authenticated Admin JWT (so the Web Portal Playground & Dashboard work seamlessly!).
func (s *Server) requireAdminOrKey(requiredScope string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawKey := strings.TrimSpace(r.Header.Get("X-API-Key"))
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if rawKey == "" && strings.HasPrefix(auth, "Bearer tsl_tel_") {
			rawKey = strings.TrimPrefix(auth, "Bearer ")
		}

		if rawKey != "" {
			k, err := s.store.GetAPIKeyByHash(security.SHA256Hex([]byte(rawKey)))
			if err != nil || !k.Active {
				writeError(w, http.StatusUnauthorized, "invalid or revoked API key")
				return
			}
			if k.ExpiresAt != nil && time.Now().UTC().After(*k.ExpiresAt) {
				writeError(w, http.StatusUnauthorized, "API key expired")
				return
			}
			if k.IPAllowlist != "" {
				ip := clientIP(r)
				allowed := false
				for _, entry := range strings.Split(k.IPAllowlist, ",") {
					if strings.TrimSpace(entry) == ip {
						allowed = true
						break
					}
				}
				if !allowed {
					writeError(w, http.StatusForbidden, "client IP "+ip+" not in API key allowlist")
					return
				}
			}
			if requiredScope != "" {
				hasScope := false
				for _, sc := range k.Scopes {
					if sc == "*" || sc == requiredScope {
						hasScope = true
						break
					}
				}
				if !hasScope {
					writeError(w, http.StatusForbidden, "API key missing required scope: "+requiredScope)
					return
				}
			}
			if !s.keyLimit.AllowWithLimit("key:"+k.ID, k.RateLimitRPM) {
				writeError(w, http.StatusTooManyRequests, "API key per-minute rate limit exceeded")
				return
			}
			if k.HourlyLimit > 0 && s.store.CountAPIKeyRecent(k.ID, time.Now().UTC().Add(-1*time.Hour)) >= k.HourlyLimit {
				writeError(w, http.StatusTooManyRequests, "API key hourly SMS limit exceeded")
				return
			}
			if k.DailyLimit > 0 && s.store.CountAPIKeyRecent(k.ID, time.Now().UTC().Add(-24*time.Hour)) >= k.DailyLimit {
				writeError(w, http.StatusTooManyRequests, "API key daily SMS limit exceeded")
				return
			}
			if k.MonthlyQuota > 0 && k.UsedMonth >= k.MonthlyQuota {
				writeError(w, http.StatusTooManyRequests, "API key monthly quota exceeded")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxAPIKeyKey, k)))
			return
		}

		// Fallback to Admin JWT
		s.requireAdmin("viewer", next).ServeHTTP(w, r)
	})
}

func (s *Server) requireGatewayAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gwID := r.Header.Get("X-Gateway-ID")
		ts := r.Header.Get("X-Gateway-Timestamp")
		nonce := r.Header.Get("X-Gateway-Nonce")
		sig := r.Header.Get("X-Gateway-Signature")
		gw, err := s.store.GetGateway(gwID)
		if err != nil || gw.Revoked {
			writeError(w, http.StatusUnauthorized, "gateway not found or revoked")
			return
		}
		secret, err := s.box.Decrypt(gw.SecretEnc)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "credential error")
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err := s.nonces.VerifyGatewayRequest(secret, gwID, r.Method, r.URL.Path, ts, nonce, sig, body); err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxGatewayKey, gw)))
	})
}

func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if strings.HasPrefix(r.URL.Path, "/api/v1/auth/") || r.URL.Path == "/api/v1/gateway/enroll" {
			if !s.authLimit.Allow("auth:" + ip) {
				writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
		} else if strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/v1/gateway/") {
			if !s.limiter.Allow("api:" + ip) {
				writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("X-Powered-By", "TSL Telephony / Thehackitect Solutions Limited")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-API-Key, X-Gateway-ID, X-Gateway-Timestamp, X-Gateway-Nonce, X-Gateway-Signature")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func getClaims(r *http.Request) *security.Claims {
	c, _ := r.Context().Value(ctxClaimsKey).(*security.Claims)
	return c
}

func getAPIKey(r *http.Request) *storage.APIKey {
	k, _ := r.Context().Value(ctxAPIKeyKey).(*storage.APIKey)
	return k
}

func getGateway(r *http.Request) *storage.Gateway {
	g, _ := r.Context().Value(ctxGatewayKey).(*storage.Gateway)
	return g
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	if xr := r.Header.Get("X-Real-IP"); xr != "" {
		return strings.TrimSpace(xr)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) loadSMTPConfig() mailer.SMTPConfig {
	raw, ok := s.store.GetSetting("smtp_config")
	if !ok || raw == "" {
		return mailer.SMTPConfig{}
	}
	var cfg mailer.SMTPConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return mailer.SMTPConfig{}
	}
	if cfg.Password != "" {
		if dec, err := s.box.Decrypt(cfg.Password); err == nil {
			cfg.Password = dec
		}
	}
	return cfg
}
