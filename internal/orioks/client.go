package orioks

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("invalid login or password")
	ErrTokenLimitExceeded = errors.New("student reached the limit of 8 tokens in ORIOKS")
	ErrInvalidToken       = errors.New("invalid or expired orioks token")
	ErrAPIFailure         = errors.New("failed to connect to orioks api")
)

type AuthResponse struct {
	Token string `json:"token"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type Student struct {
	RecordBookID int    `json:"record_book_id"`
	FullName     string `json:"full_name"`
	Group        string `json:"group"`
	Course       int    `json:"course"`
	Department   string `json:"department"`
}

type Client struct {
	httpClient *http.Client
	baseURL    string
	userAgent  string
}

type Option func(*Client)

// WithBaseURL overrides the base URL (useful for testing).
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = url
	}
}

// WithHTTPClient overrides the underlying http.Client.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

func NewClient(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		baseURL:    "https://orioks.miet.ru/api/v1",
		// User-Agent format according to ORIOKS spec: <app>/<app-version> <os>[ <os-version>]
		userAgent: "mc_outpost_auth/1.0 Linux/6.6",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Authenticate performs GET /api/v1/auth with Basic Auth and returns a 32-char Bearer token.
func (c *Client) Authenticate(login, password string) (string, error) {
	reqURL := fmt.Sprintf("%s/auth", c.baseURL)
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create auth request: %w", err)
	}

	rawAuth := fmt.Sprintf("%s:%s", login, password)
	encodedAuth := base64.StdEncoding.EncodeToString([]byte(rawAuth))

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Basic %s", encodedAuth))
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrAPIFailure, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", ErrInvalidCredentials
	}
	if resp.StatusCode == http.StatusForbidden {
		return "", ErrTokenLimitExceeded
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("orioks returned unexpected status: %d", resp.StatusCode)
	}

	var authResp AuthResponse
	if err := json.NewDecoder(resp.Body).Decode(&authResp); err != nil {
		return "", fmt.Errorf("failed to parse auth response: %w", err)
	}

	if len(authResp.Token) != 32 {
		return "", errors.New("invalid token length received from orioks")
	}

	return authResp.Token, nil
}

// GetStudentProfile fetches student information using an existing Bearer token.
func (c *Client) GetStudentProfile(token string) (*Student, error) {
	reqURL := fmt.Sprintf("%s/student", c.baseURL)
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create student request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAPIFailure, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("orioks returned unexpected status: %d", resp.StatusCode)
	}

	var student Student
	if err := json.NewDecoder(resp.Body).Decode(&student); err != nil {
		return nil, fmt.Errorf("failed to decode student profile: %w", err)
	}

	if student.RecordBookID == 0 {
		return nil, errors.New("empty student identifier in response")
	}

	return &student, nil
}

func (s *Student) GetRecordBookString() string {
	return strconv.Itoa(s.RecordBookID)
}

type RevokeResponse struct {
	Info string `json:"info"`
}

// RevokeToken strictly revokes the token and actively probes ORIOKS to verify it is dead.
func (c *Client) RevokeToken(token string) error {
	reqURL := fmt.Sprintf("%s/student/tokens/%s", c.baseURL, token)
	req, err := http.NewRequest(http.MethodDelete, reqURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create delete token request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrAPIFailure, err)
	}
	defer resp.Body.Close()

	// If token was already revoked/invalid, target state is already achieved (idempotency)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
		return nil
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("unexpected status from orioks on delete: %d", resp.StatusCode)
	}

	// Best-effort decode (do not fail if ORIOKS returns empty 200/204 body; probe below is authoritative)
	var revokeResp RevokeResponse
	_ = json.NewDecoder(resp.Body).Decode(&revokeResp)

	// Active Verification Probe: attempt to use the revoked token
	probeReq, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/student", c.baseURL), nil)
	if err != nil {
		return fmt.Errorf("failed to create revocation probe request: %w", err)
	}
	probeReq.Header.Set("Accept", "application/json")
	probeReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
	probeReq.Header.Set("User-Agent", c.userAgent)

	probeResp, err := c.httpClient.Do(probeReq)
	if err != nil {
		return fmt.Errorf("revocation probe failed (unable to confirm token death): %w", err)
	}
	defer probeResp.Body.Close()

	// Proof of death: token MUST yield 401 Unauthorized or 403 Forbidden
	if probeResp.StatusCode != http.StatusUnauthorized && probeResp.StatusCode != http.StatusForbidden {
		return fmt.Errorf("token verification failed: token is still active after deletion (status %d)", probeResp.StatusCode)
	}

	return nil
}

// RevokeTokenWithRetry attempts strict token revocation up to maxAttempts times with short backoff.
// Prevents leaking slots from the student's 8-token ORIOKS quota on transient network/5xx glitches.
func (c *Client) RevokeTokenWithRetry(token string, maxAttempts int) error {
	if token == "" {
		return nil
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := c.RevokeToken(token); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < maxAttempts {
			time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
		}
	}
	return lastErr
}
