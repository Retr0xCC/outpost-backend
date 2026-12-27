package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/storage"
)

// PushNotifier sends an interactive Telegram login confirmation prompt to the account owner.
type PushNotifier interface {
	SendLoginPrompt(tgID int64, requestID, nick, ip, lang string) error
}

// Server exposes internal authentication endpoints for the Pumpkin Rust WASM plugin.
type Server struct {
	httpServer *http.Server
	store      *storage.Storage
	logins     *LoginManager
	notifier   PushNotifier
	secret     string
}

// NewServer constructs an internal HTTP API server.
func NewServer(listenAddr, internalSecret string, store *storage.Storage, logins *LoginManager, notifier PushNotifier) *Server {
	s := &Server{
		store:    store,
		logins:   logins,
		notifier: notifier,
		secret:   internalSecret,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /api/internal/verify", s.withSecret(s.handleVerify))
	mux.HandleFunc("POST /api/internal/login-request", s.withSecret(s.handleLoginRequest))
	mux.HandleFunc("GET /api/internal/login-status/{request_id}", s.withSecret(s.handleLoginStatus))

	s.httpServer = &http.Server{
		Addr:              listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	return s
}

// Handler returns the underlying HTTP handler (useful for httptest).
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

// Start begins serving HTTP requests until Shutdown is called.
func (s *Server) Start() error {
	log.Printf("[INFO] Internal HTTP API listening on %s", s.httpServer.Addr)
	err := s.httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown gracefully drains active HTTP requests.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

func (s *Server) withSecret(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.secret != "" {
			provided := r.Header.Get("X-Internal-Secret")
			if subtle.ConstantTimeCompare([]byte(provided), []byte(s.secret)) != 1 {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"status": "forbidden",
					"error":  "invalid internal secret",
				})
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type verifyRequest struct {
	MinecraftNick string `json:"minecraft_nick"`
	AuthToken     string `json:"auth_token"`
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	var req verifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "bad_request",
			"error":  "invalid json payload",
		})
		return
	}

	req.MinecraftNick = strings.TrimSpace(req.MinecraftNick)
	req.AuthToken = strings.TrimSpace(req.AuthToken)
	if req.MinecraftNick == "" || req.AuthToken == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "bad_request",
			"error":  "minecraft_nick and auth_token are required",
		})
		return
	}

	user, err := s.store.VerifyAuthToken(req.MinecraftNick, req.AuthToken)
	if err != nil {
		var caseErr *storage.NickCaseMismatchError
		if errors.As(err, &caseErr) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"status":        "case_mismatch",
				"expected_nick": caseErr.Expected,
				"error":         caseErr.Error(),
			})
			return
		}
		if errors.Is(err, storage.ErrUserNotFound) || errors.Is(err, storage.ErrInvalidAuthToken) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"status": "unauthorized",
				"error":  "invalid nickname or token",
			})
			return
		}
		log.Printf("[ERROR] VerifyAuthToken failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"status": "error",
			"error":  "internal database error",
		})
		return
	}

	if s.logins != nil {
		s.logins.ClearNickPending(user.MinecraftNick.String)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "authorized",
		"minecraft_nick": user.MinecraftNick.String,
		"full_name":      user.FullName.String,
		"study_group":    user.StudyGroup.String,
	})
}

type loginRequestPayload struct {
	MinecraftNick string `json:"minecraft_nick"`
	IP            string `json:"ip"`
}

func (s *Server) handleLoginRequest(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	var req loginRequestPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "bad_request",
			"error":  "invalid json payload",
		})
		return
	}

	req.MinecraftNick = strings.TrimSpace(req.MinecraftNick)
	req.IP = strings.TrimSpace(req.IP)
	if req.MinecraftNick == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "bad_request",
			"error":  "minecraft_nick is required",
		})
		return
	}
	if req.IP == "" {
		req.IP = "unknown"
	}

	user, err := s.store.CheckRegisteredNick(req.MinecraftNick)
	if err != nil {
		var caseErr *storage.NickCaseMismatchError
		if errors.As(err, &caseErr) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"status":        "case_mismatch",
				"expected_nick": caseErr.Expected,
				"error":         caseErr.Error(),
			})
			return
		}
		if errors.Is(err, storage.ErrUserNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"status": "unregistered",
				"error":  "nickname is not registered",
			})
			return
		}
		log.Printf("[ERROR] CheckRegisteredNick failed: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"status": "error",
			"error":  "internal database error",
		})
		return
	}

	// Fast path: if the player explicitly remembered this IP within the last 24h, approve immediately.
	if trusted, trustErr := s.store.IsTrustedSession(user.MinecraftNick.String, req.IP); trustErr == nil && trusted {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         StatusApproved,
			"minecraft_nick": user.MinecraftNick.String,
			"full_name":      user.FullName.String,
			"study_group":    user.StudyGroup.String,
			"trusted_ip":     true,
		})
		return
	}

	// Respect user's opt-out of Telegram Push notifications (token-only login mode).
	if !user.PushEnabled {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":         StatusPushDisabled,
			"minecraft_nick": user.MinecraftNick.String,
		})
		return
	}

	loginReq, created, retryAfter := s.logins.CreateOrReuse(
		user.MinecraftNick.String,
		user.TelegramID,
		user.FullName.String,
		user.StudyGroup.String,
		req.IP,
	)
	if retryAfter > 0 {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"status":      "rate_limited",
			"retry_after": int(math.Ceil(retryAfter.Seconds())),
			"error":       "too many login requests for this nickname",
		})
		return
	}

	if created && s.notifier != nil {
		if err := s.notifier.SendLoginPrompt(
			user.TelegramID,
			loginReq.ID,
			user.MinecraftNick.String,
			req.IP,
			user.Language,
		); err != nil {
			s.logins.Rollback(loginReq.ID)
			log.Printf("[ERROR] Failed to send Telegram login push for %s: %v", user.MinecraftNick.String, err)
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"status": "push_failed",
				"error":  "failed to deliver telegram confirmation",
			})
			return
		}
	}

	expiresIn := int(math.Ceil(time.Until(loginReq.ExpiresAt).Seconds()))
	if expiresIn < 0 {
		expiresIn = 0
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":         loginReq.Status,
		"request_id":     loginReq.ID,
		"minecraft_nick": loginReq.Nick,
		"expires_in":     expiresIn,
	})
}

func (s *Server) handleLoginStatus(w http.ResponseWriter, r *http.Request) {
	reqID := strings.TrimSpace(r.PathValue("request_id"))
	if reqID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status": "bad_request",
			"error":  "request_id is required",
		})
		return
	}

	loginReq, ok := s.logins.PollStatus(reqID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"status": "not_found",
			"error":  "login request not found",
		})
		return
	}

	resp := map[string]any{
		"status":         loginReq.Status,
		"minecraft_nick": loginReq.Nick,
	}
	if loginReq.Status == StatusApproved {
		resp["full_name"] = loginReq.FullName
		resp["study_group"] = loginReq.StudyGroup
	}

	writeJSON(w, http.StatusOK, resp)
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
