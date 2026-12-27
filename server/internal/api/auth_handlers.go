package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/config"
	"github.com/TheHackitect/tsl-telephony/server/internal/mailer"
	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	"github.com/TheHackitect/tsl-telephony/server/internal/storage"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	users, _ := s.store.UserCount()
	gws, _ := s.store.ListGateways("")
	online := 0
	for _, g := range gws {
		if s.hub.IsGatewayOnline(g.ID) {
			online++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":           "ok",
		"product":          "TSL Telephony",
		"vendor":           "Thehackitect Solutions Limited",
		"website":          "https://tslweb.site",
		"version":          config.AppVersion,
		"uptime_sec":       int64(time.Since(s.startedAt).Seconds()),
		"initialized":      users > 0,
		"gateways_total":   len(gws),
		"gateways_online":  online,
		"ws_gateways":      s.hub.OnlineCount(),
	})
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	n, _ := s.store.UserCount()
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized":     n > 0,
		"smtp_configured": s.loadSMTPConfig().Configured(),
		"version":         config.AppVersion,
	})
}

func (s *Server) handleInitialSetup(w http.ResponseWriter, r *http.Request) {
	if n, err := s.store.UserCount(); err != nil || n > 0 {
		writeError(w, http.StatusConflict, "server already initialized")
		return
	}
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil || !strings.Contains(req.Email, "@") || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "valid email, name, and password (8+ chars) required")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = "TSL Telephony Admin"
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := s.store.CreateUser(req.Email, req.Name, hash, "super_admin")
	if err != nil {
		writeError(w, http.StatusConflict, "unable to create initial administrator")
		return
	}
	_, _ = s.store.CreatePool("OTP Express Pool", "otp", "High-priority low-latency OTP pool with auto-delete", "random", 500, 1500, 60, 400)
	_, _ = s.store.CreatePool("Marketing & Follow-Up", "marketing", "Paced anti-spam bulk SMS & two-way conversation pool", "least_used", 3000, 8000, 35, 220)
	_ = s.store.AppendAudit(u.ID, u.Email, u.Role, "auth.initial_setup", "user", u.ID, clientIP(r), nil)
	s.issueSessionResponse(w, r, u)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	u, err := s.store.GetUserByEmail(req.Email)
	if err != nil || !u.Active || !security.VerifyPassword(req.Password, u.PasswordHash) {
		_ = s.store.AppendAudit("", req.Email, "", "auth.login_failed", "user", req.Email, clientIP(r), nil)
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	if u.MFAEnabled {
		smtpCfg := s.loadSMTPConfig()
		if !smtpCfg.Configured() {
			writeError(w, http.StatusServiceUnavailable, "MFA enabled but SMTP is not configured")
			return
		}
		code, _ := security.GenerateOTP(6)
		_ = s.store.CreateOTP(u.ID, u.Email, "login_mfa", security.SHA256Hex([]byte(code)), 10*time.Minute)
		if err := mailer.SendOTP(smtpCfg, u.Email, "Administrator Login", code); err != nil {
			writeError(w, http.StatusBadGateway, "SMTP error: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"mfa_required": true, "email": u.Email, "message": "6-digit OTP sent to your email."})
		return
	}
	_ = s.store.UpdateUserLogin(u.ID)
	_ = s.store.AppendAudit(u.ID, u.Email, u.Role, "auth.login", "user", u.ID, clientIP(r), nil)
	s.issueSessionResponse(w, r, u)
}

func (s *Server) handleVerifyOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	uid, err := s.store.VerifyOTP(req.Email, "login_mfa", security.SHA256Hex([]byte(strings.TrimSpace(req.Code))))
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	u, err := s.store.GetUserByID(uid)
	if err != nil || !u.Active {
		writeError(w, http.StatusUnauthorized, "account inactive")
		return
	}
	_ = s.store.UpdateUserLogin(u.ID)
	s.issueSessionResponse(w, r, u)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := readJSON(r, &req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refresh_token required")
		return
	}
	uid, err := s.store.ConsumeRefreshToken(security.SHA256Hex([]byte(req.RefreshToken)))
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	u, err := s.store.GetUserByID(uid)
	if err != nil || !u.Active {
		writeError(w, http.StatusUnauthorized, "account inactive")
		return
	}
	s.issueSessionResponse(w, r, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	_ = s.store.RevokeUserTokens(c.UserID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	u, err := s.store.GetUserByID(c.UserID)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleToggleMyMFA(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Enabled bool `json:"enabled"`
	}
	_ = readJSON(r, &req)
	if req.Enabled && !s.loadSMTPConfig().Configured() {
		writeError(w, http.StatusBadRequest, "configure SMTP before enabling email OTP MFA")
		return
	}
	_ = s.store.UpdateUserMFA(c.UserID, req.Enabled)
	writeJSON(w, http.StatusOK, map[string]any{"mfa_enabled": req.Enabled})
}

func (s *Server) handleChangeMyPassword(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := readJSON(r, &req); err != nil || len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "current_password and new_password (8+ chars) required")
		return
	}
	u, err := s.store.GetUserByID(c.UserID)
	if err != nil || !security.VerifyPassword(req.CurrentPassword, u.PasswordHash) {
		writeError(w, http.StatusUnauthorized, "current password incorrect")
		return
	}
	hash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.store.UpdateUserPassword(u.ID, hash)
	_ = s.store.AppendAudit(u.ID, u.Email, u.Role, "auth.password_changed", "user", u.ID, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := readJSON(r, &req); err != nil || !strings.Contains(req.Email, "@") {
		writeError(w, http.StatusBadRequest, "valid email required")
		return
	}
	smtpCfg := s.loadSMTPConfig()
	if !smtpCfg.Configured() {
		writeError(w, http.StatusServiceUnavailable, "SMTP is not configured on this server")
		return
	}
	if u, err := s.store.GetUserByEmail(req.Email); err == nil && u.Active {
		if code, err := security.GenerateOTP(6); err == nil {
			_ = s.store.CreateOTP(u.ID, u.Email, "password_reset", security.SHA256Hex([]byte(code)), 10*time.Minute)
			_ = mailer.SendOTP(smtpCfg, u.Email, "Password Recovery", code)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "If an account exists for that email, a 6-digit recovery code was sent via SMTP."})
}

func (s *Server) handlePasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := readJSON(r, &req); err != nil || len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "email, code, and new_password (8+ chars) required")
		return
	}
	uid, err := s.store.VerifyOTP(req.Email, "password_reset", security.SHA256Hex([]byte(strings.TrimSpace(req.Code))))
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	hash, err := security.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.store.UpdateUserPassword(uid, hash)
	_ = s.store.RevokeUserTokens(uid)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) issueSessionResponse(w http.ResponseWriter, r *http.Request, u *storage.User) {
	access, exp, err := s.tokens.IssueAccessToken(u.ID, u.Email, u.Role, u.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token error")
		return
	}
	rawRef := security.RandomHex(32)
	_ = s.store.SaveRefreshToken(u.ID, security.SHA256Hex([]byte(rawRef)), r.UserAgent(), clientIP(r), time.Now().UTC().Add(s.tokens.RefreshTTL()))
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": rawRef,
		"expires_at":    exp,
		"user":          u,
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, _ := s.store.ListUsers()
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil || !strings.Contains(req.Email, "@") || len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "email and password (8+ chars) required")
		return
	}
	if _, ok := roleRank[req.Role]; !ok {
		req.Role = "developer"
	}
	hash, _ := security.HashPassword(req.Password)
	u, err := s.store.CreateUser(req.Email, req.Name, hash, req.Role)
	if err != nil {
		writeError(w, http.StatusConflict, "user already exists")
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "user.create", "user", u.ID, clientIP(r), map[string]any{"role": u.Role})
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	if id == c.UserID {
		writeError(w, http.StatusBadRequest, "cannot delete yourself")
		return
	}
	_ = s.store.DeleteUser(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetSMTP(w http.ResponseWriter, r *http.Request) {
	cfg := s.loadSMTPConfig()
	cfg.Password = ""
	writeJSON(w, http.StatusOK, map[string]any{"smtp": cfg, "configured": cfg.Configured()})
}

func (s *Server) handleUpdateSMTP(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req mailer.SMTPConfig
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	existing := s.loadSMTPConfig()
	if req.Password == "" {
		req.Password = existing.Password
	}
	if req.Password != "" {
		if enc, err := s.box.Encrypt(req.Password); err == nil {
			req.Password = enc
		}
	}
	raw, _ := json.Marshal(req)
	_ = s.store.SetSetting("smtp_config", string(raw))
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "settings.smtp_update", "settings", "smtp_config", clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestSMTP(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		To string `json:"to"`
	}
	_ = readJSON(r, &req)
	if req.To == "" {
		req.To = c.Email
	}
	if err := mailer.SendEmail(s.loadSMTPConfig(), req.To, "TSL Telephony SMTP Test", "Your TSL Telephony SMTP configuration works properly."); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListAudit(w http.ResponseWriter, r *http.Request) {
	lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	logs, _ := s.store.ListAuditLogs(lim)
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleVerifyAudit(w http.ResponseWriter, r *http.Request) {
	valid, count, err := s.store.VerifyAuditChain()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"valid": valid, "entries": count})
}
