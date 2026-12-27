package api

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

const (
	StatusPending      = "pending"
	StatusApproved     = "approved"
	StatusDenied       = "denied"
	StatusExpired      = "expired"
	StatusConsumed     = "consumed"
	StatusPushDisabled = "push_disabled"

	denyIPBlockDuration = 10 * time.Minute
)

// LoginRequest tracks a single in-flight Telegram Push login approval.
type LoginRequest struct {
	ID         string
	Nick       string
	TelegramID int64
	FullName   string
	StudyGroup string
	IP         string
	Status     string
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

// LoginManager manages pending Telegram Push login requests with per-nickname anti-spam
// progressive cooldowns and denied-IP blocks.
type LoginManager struct {
	mu            sync.Mutex
	requests      map[string]*LoginRequest // request_id -> request
	activeByNick  map[string]string        // lowercase nick -> latest request_id
	lastPushNick  map[string]time.Time     // lowercase nick -> last push sent time
	unapprovedCnt map[string]int           // lowercase nick -> consecutive unapproved pushes
	deniedIPUntil map[string]time.Time     // "nick|ip" -> blocked until
	ttl           time.Duration
	cooldown      time.Duration
}

// NewLoginManager creates a LoginManager with specified request TTL and base per-nickname cooldown.
func NewLoginManager(ttl, cooldown time.Duration) *LoginManager {
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	if cooldown <= 0 {
		cooldown = 20 * time.Second
	}
	return &LoginManager{
		requests:      make(map[string]*LoginRequest),
		activeByNick:  make(map[string]string),
		lastPushNick:  make(map[string]time.Time),
		unapprovedCnt: make(map[string]int),
		deniedIPUntil: make(map[string]time.Time),
		ttl:           ttl,
		cooldown:      cooldown,
	}
}

func denyKey(nickKey, ip string) string {
	return nickKey + "|" + ip
}

func (m *LoginManager) effectiveCooldown(nickKey string) time.Duration {
	switch m.unapprovedCnt[nickKey] {
	case 0, 1:
		return m.cooldown
	case 2:
		return 60 * time.Second
	case 3:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// CreateOrReuse creates a new pending login request for a registered player.
// If an active pending request already exists for the same nickname and IP, it is reused
// without triggering a duplicate Telegram notification (created == false).
// If a push was sent recently within the cooldown window, retryAfter > 0 is returned.
func (m *LoginManager) CreateOrReuse(nick string, tgID int64, fullName, studyGroup, ip string) (req *LoginRequest, created bool, retryAfter time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	m.cleanupLocked(now)

	nickKey := strings.ToLower(nick)

	// Block (nick, ip) temporarily if the owner explicitly denied a push from this IP
	if ip != "" && ip != "unknown" {
		if until, ok := m.deniedIPUntil[denyKey(nickKey, ip)]; ok && now.Before(until) {
			return nil, false, until.Sub(now)
		}
	}

	// Reuse active pending request if same nick and IP reconnects before expiry
	if existingID, ok := m.activeByNick[nickKey]; ok {
		if existing, exists := m.requests[existingID]; exists {
			if existing.Status == StatusPending && now.Before(existing.ExpiresAt) && existing.IP == ip {
				copyReq := *existing
				return &copyReq, false, 0
			}
		}
	}

	// Progressive per-nickname anti-spam cooldown (resets on successful login)
	if lastSent, ok := m.lastPushNick[nickKey]; ok {
		cd := m.effectiveCooldown(nickKey)
		elapsed := now.Sub(lastSent)
		if elapsed < cd {
			return nil, false, cd - elapsed
		}
	}

	// Expire any previous pending request for this nickname
	if prevID, ok := m.activeByNick[nickKey]; ok {
		if prev, exists := m.requests[prevID]; exists && prev.Status == StatusPending {
			prev.Status = StatusExpired
		}
	}

	id := generateRequestID()
	newReq := &LoginRequest{
		ID:         id,
		Nick:       nick,
		TelegramID: tgID,
		FullName:   fullName,
		StudyGroup: studyGroup,
		IP:         ip,
		Status:     StatusPending,
		CreatedAt:  now,
		ExpiresAt:  now.Add(m.ttl),
	}

	m.requests[id] = newReq
	m.activeByNick[nickKey] = id
	m.lastPushNick[nickKey] = now
	m.unapprovedCnt[nickKey]++

	copyReq := *newReq
	return &copyReq, true, 0
}

// Rollback deletes a newly created request if sending the Telegram push failed,
// freeing the cooldown so the player can retry immediately.
func (m *LoginManager) Rollback(requestID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	req, ok := m.requests[requestID]
	if !ok {
		return
	}
	nickKey := strings.ToLower(req.Nick)
	delete(m.requests, requestID)
	if m.activeByNick[nickKey] == requestID {
		delete(m.activeByNick, nickKey)
	}
	delete(m.lastPushNick, nickKey)
	if m.unapprovedCnt[nickKey] > 0 {
		m.unapprovedCnt[nickKey]--
	}
}

// Resolve approves or denies a pending login request if invoked by the rightful Telegram owner.
// Returns the updated snapshot and true on success, or nil and false if not found / unauthorized / already resolved.
func (m *LoginManager) Resolve(requestID string, telegramID int64, approve bool) (*LoginRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	req, ok := m.requests[requestID]
	if !ok {
		return nil, false
	}
	if req.TelegramID != telegramID {
		return nil, false
	}
	if req.Status != StatusPending {
		return nil, false
	}
	if now.After(req.ExpiresAt) {
		req.Status = StatusExpired
		return nil, false
	}

	nickKey := strings.ToLower(req.Nick)
	if approve {
		req.Status = StatusApproved
		delete(m.unapprovedCnt, nickKey)
	} else {
		req.Status = StatusDenied
		if req.IP != "" && req.IP != "unknown" {
			m.deniedIPUntil[denyKey(nickKey, req.IP)] = now.Add(denyIPBlockDuration)
		}
	}

	copyReq := *req
	return &copyReq, true
}

// PollStatus returns the current status of a login request.
// When status is "approved", it is consumed atomically on first read to prevent replay attacks.
func (m *LoginManager) PollStatus(requestID string) (*LoginRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	req, ok := m.requests[requestID]
	if !ok {
		return nil, false
	}

	if req.Status == StatusPending && now.After(req.ExpiresAt) {
		req.Status = StatusExpired
	}

	copyReq := *req

	// One-time consumption of approval token to prevent replay
	if req.Status == StatusApproved {
		req.Status = StatusConsumed
	}

	return &copyReq, true
}

// ClearNickPending marks any active pending request for a nickname as consumed
// (e.g. when the player authenticates directly via /auth <token>).
func (m *LoginManager) ClearNickPending(nick string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	nickKey := strings.ToLower(nick)
	delete(m.unapprovedCnt, nickKey)
	if id, ok := m.activeByNick[nickKey]; ok {
		if req, exists := m.requests[id]; exists && req.Status == StatusPending {
			req.Status = StatusConsumed
		}
	}
}

func (m *LoginManager) cleanupLocked(now time.Time) {
	retention := 20 * time.Minute
	for id, req := range m.requests {
		if now.Sub(req.CreatedAt) > retention {
			delete(m.requests, id)
		}
	}
	for nickKey, last := range m.lastPushNick {
		if now.Sub(last) > retention {
			delete(m.lastPushNick, nickKey)
			delete(m.unapprovedCnt, nickKey)
		}
	}
	for k, until := range m.deniedIPUntil {
		if !now.Before(until) {
			delete(m.deniedIPUntil, k)
		}
	}
}

func generateRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
