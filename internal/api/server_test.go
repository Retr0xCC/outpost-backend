package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/api"
	"github.com/Retr0xCC/outpost-backend/internal/storage"
)

type mockNotifier struct {
	sentCount int
	lastReqID string
	lastTgID  int64
	lastNick  string
	lastIP    string
	failErr   error
}

func (m *mockNotifier) SendLoginPrompt(tgID int64, requestID, nick, ip, _ string) error {
	if m.failErr != nil {
		return m.failErr
	}
	m.sentCount++
	m.lastTgID = tgID
	m.lastReqID = requestID
	m.lastNick = nick
	m.lastIP = ip
	return nil
}

func setupAPITest(t *testing.T, secret string) (*api.Server, *storage.Storage, *api.LoginManager, *mockNotifier, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "api-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	store, err := storage.New(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		t.Fatalf("failed to init storage: %v", err)
	}
	if err := store.LinkOrioksStudent(1001, "8120843", "tok32chars0000000000000000000000", "Ivan Ivanov", "IKTSS-11", "ru"); err != nil {
		t.Fatalf("failed to link student: %v", err)
	}
	if err := store.SetMinecraftNick(1001, "Retr0", "abcdef0123456789abcdef0123456789"); err != nil {
		t.Fatalf("failed to set nick: %v", err)
	}

	logins := api.NewLoginManager(60*time.Second, 20*time.Second)
	notifier := &mockNotifier{}
	srv := api.NewServer("127.0.0.1:0", secret, store, logins, notifier)

	cleanup := func() {
		_ = store.Close()
		_ = os.RemoveAll(tmpDir)
	}
	return srv, store, logins, notifier, cleanup
}

func TestVerifyEndpoint(t *testing.T) {
	const secret = "top-secret-key"
	srv, _, _, _, cleanup := setupAPITest(t, secret)
	defer cleanup()

	// 1. Missing secret -> 403
	req := httptest.NewRequest(http.MethodPost, "/api/internal/verify", bytes.NewBufferString(`{"minecraft_nick":"Retr0","auth_token":"abcdef0123456789abcdef0123456789"}`))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without secret, got %d", rec.Code)
	}

	// 2. Valid credentials with secret -> 200
	req = httptest.NewRequest(http.MethodPost, "/api/internal/verify", bytes.NewBufferString(`{"minecraft_nick":"Retr0","auth_token":"abcdef0123456789abcdef0123456789"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["status"] != "authorized" || body["study_group"] != "IKTSS-11" {
		t.Fatalf("unexpected body: %+v", body)
	}

	// 3. Wrong case -> 409 Conflict with expected_nick
	req = httptest.NewRequest(http.MethodPost, "/api/internal/verify", bytes.NewBufferString(`{"minecraft_nick":"retr0","auth_token":"abcdef0123456789abcdef0123456789"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on case mismatch, got %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["expected_nick"] != "Retr0" {
		t.Fatalf("expected expected_nick=Retr0, got %+v", body)
	}

	// 4. Wrong token -> 401
	req = httptest.NewRequest(http.MethodPost, "/api/internal/verify", bytes.NewBufferString(`{"minecraft_nick":"Retr0","auth_token":"wrong"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong token, got %d", rec.Code)
	}
}

func TestTelegramPushLoginLifecycle(t *testing.T) {
	const secret = "push-secret"
	srv, _, logins, notifier, cleanup := setupAPITest(t, secret)
	defer cleanup()

	// 1. Unregistered nick -> 404
	req := httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Unknown","ip":"10.0.0.1"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown nick, got %d", rec.Code)
	}

	// 2. Registered nick -> 200 pending & Telegram push sent
	req = httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"203.0.113.5"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if notifier.sentCount != 1 || notifier.lastTgID != 1001 || notifier.lastIP != "203.0.113.5" {
		t.Fatalf("unexpected notifier state: %+v", notifier)
	}

	var createResp struct {
		Status    string `json:"status"`
		RequestID string `json:"request_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createResp)
	if createResp.Status != api.StatusPending || createResp.RequestID == "" {
		t.Fatalf("unexpected create response: %+v", createResp)
	}

	// 3. Same nick + same IP reuses existing request without duplicate push
	req = httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"203.0.113.5"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || notifier.sentCount != 1 {
		t.Fatalf("expected request reuse without second push, code=%d sentCount=%d", rec.Code, notifier.sentCount)
	}

	// 4. Different IP within cooldown -> 429 rate_limited
	req = httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"198.51.100.9"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on rapid push from another IP, got %d", rec.Code)
	}

	// 5. Wrong Telegram owner cannot approve
	if _, ok := logins.Resolve(createResp.RequestID, 9999, true); ok {
		t.Fatal("non-owner telegram id must not be allowed to approve login")
	}

	// 6. Owner approves
	if _, ok := logins.Resolve(createResp.RequestID, 1001, true); !ok {
		t.Fatal("owner should be able to approve login")
	}

	// 7. First poll returns approved with profile data
	req = httptest.NewRequest(http.MethodGet, "/api/internal/login-status/"+createResp.RequestID, nil)
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on status poll, got %d", rec.Code)
	}
	var pollResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &pollResp)
	if pollResp["status"] != api.StatusApproved || pollResp["study_group"] != "IKTSS-11" {
		t.Fatalf("expected approved response with group, got %+v", pollResp)
	}

	// 8. Second poll must NOT return approved again (anti-replay)
	req = httptest.NewRequest(http.MethodGet, "/api/internal/login-status/"+createResp.RequestID, nil)
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &pollResp)
	if pollResp["status"] != api.StatusConsumed {
		t.Fatalf("expected consumed status on second poll, got %+v", pollResp)
	}
}

func TestTrustedIPAutoApprove(t *testing.T) {
	const secret = "trusted-secret"
	srv, store, _, notifier, cleanup := setupAPITest(t, secret)
	defer cleanup()

	if err := store.SaveTrustedSession("Retr0", "203.0.113.77", time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("failed to save trusted session: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"203.0.113.77"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for trusted IP, got %d: %s", rec.Code, rec.Body.String())
	}
	if notifier.sentCount != 0 {
		t.Fatalf("expected 0 telegram pushes for trusted IP, got %d", notifier.sentCount)
	}

	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["status"] != api.StatusApproved || resp["trusted_ip"] != true || resp["study_group"] != "IKTSS-11" {
		t.Fatalf("unexpected trusted IP response: %+v", resp)
	}
}

func TestPushDisabledAndDeniedIPBlock(t *testing.T) {
	const secret = "spam-secret"
	srv, store, logins, notifier, cleanup := setupAPITest(t, secret)
	defer cleanup()

	// 1. Trigger a push and explicitly deny it -> attacker IP must be blocked for 10m
	req := httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"198.51.100.55"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || notifier.sentCount != 1 {
		t.Fatalf("expected first push sent, code=%d sent=%d", rec.Code, notifier.sentCount)
	}
	var createResp struct {
		RequestID string `json:"request_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createResp)
	if _, ok := logins.Resolve(createResp.RequestID, 1001, false); !ok {
		t.Fatal("owner should be able to deny login")
	}

	// Same attacker IP must immediately receive 429 with no new push
	req = httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"198.51.100.55"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests || notifier.sentCount != 1 {
		t.Fatalf("expected denied IP blocked with 429, code=%d sent=%d", rec.Code, notifier.sentCount)
	}

	// 2. Disable Telegram Push in user settings -> status=push_disabled, no push sent
	if err := store.SetPushEnabled(1001, false); err != nil {
		t.Fatalf("SetPushEnabled(false) failed: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/internal/login-request", bytes.NewBufferString(`{"minecraft_nick":"Retr0","ip":"203.0.113.99"}`))
	req.Header.Set("X-Internal-Secret", secret)
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || notifier.sentCount != 1 {
		t.Fatalf("expected 200 push_disabled without sending push, code=%d sent=%d", rec.Code, notifier.sentCount)
	}
	var disabledResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &disabledResp)
	if disabledResp["status"] != api.StatusPushDisabled {
		t.Fatalf("expected status=%q, got %+v", api.StatusPushDisabled, disabledResp)
	}
}
