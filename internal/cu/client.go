package cu

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

var (
	ErrInvalidCookie = errors.New("invalid or expired central university bff.cookie")
	ErrNotEnrolled   = errors.New("central university account has no active enrollment")
	ErrAPIFailure    = errors.New("failed to connect to central university lms api")
)

// Student represents the payload returned by GET /api/micro-lms/students/me.
type Student struct {
	ID              string  `json:"id"`
	LastName        string  `json:"lastName"`
	FirstName       string  `json:"firstName"`
	MiddleName      *string `json:"middleName"`
	UniversityEmail string  `json:"universityEmail"`
	TimeAccount     string  `json:"timeAccount"`
	StudyStartYear  *int    `json:"studyStartYear"`
	StudyLevel      string  `json:"studyLevel"`
}

// ExternalID returns the globally unique identifier stored in SQLite (prefixed to avoid collisions).
func (s *Student) ExternalID() string {
	return "cu:" + strings.TrimSpace(s.ID)
}

// FullName constructs a human-readable student name with graceful fallback.
func (s *Student) FullName() string {
	parts := make([]string, 0, 3)
	if v := strings.TrimSpace(s.LastName); v != "" {
		parts = append(parts, v)
	}
	if v := strings.TrimSpace(s.FirstName); v != "" {
		parts = append(parts, v)
	}
	if s.MiddleName != nil {
		if v := strings.TrimSpace(*s.MiddleName); v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	if v := strings.TrimSpace(s.UniversityEmail); v != "" {
		return v
	}
	return strings.TrimSpace(s.TimeAccount)
}

// StudyGroupTag derives a concise in-game tag (e.g. "ЦУ-24", "ЦУ-25М", "ЦУ").
func (s *Student) StudyGroupTag() string {
	isMaster := strings.EqualFold(strings.TrimSpace(s.StudyLevel), "master")
	if s.StudyStartYear != nil && *s.StudyStartYear >= 2000 {
		yy := *s.StudyStartYear % 100
		if isMaster {
			return fmt.Sprintf("ЦУ-%02dМ", yy)
		}
		return fmt.Sprintf("ЦУ-%02d", yy)
	}
	if isMaster {
		return "ЦУ-М"
	}
	return "ЦУ"
}

// Client verifies Central University students via the LMS API using an ephemeral bff.cookie.
type Client struct {
	httpClient *http.Client
	baseURL    string
	userAgent  string
}

type Option func(*Client)

// WithBaseURL overrides the API base URL (useful for testing).
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(url, "/")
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
		baseURL:    "https://my.centraluniversity.ru/api",
		userAgent:  "mc_outpost_auth/1.0",
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// NormalizeCookie strips optional "Cookie:" / "bff.cookie=" prefixes and surrounding whitespace/quotes.
func NormalizeCookie(raw string) string {
	s := strings.TrimSpace(raw)
	// Handle full Cookie header pastes containing multiple cookies separated by ';'
	if strings.Contains(s, ";") {
		for _, part := range strings.Split(s, ";") {
			p := strings.TrimSpace(part)
			if strings.HasPrefix(strings.ToLower(p), "bff.cookie=") {
				s = p
				break
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(s), "cookie:") {
		s = strings.TrimSpace(s[len("cookie:"):])
	}
	if strings.HasPrefix(strings.ToLower(s), "bff.cookie=") {
		s = strings.TrimSpace(s[len("bff.cookie="):])
	}
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s)
}

// GetStudentProfile performs a one-shot GET /micro-lms/students/me verification using bff.cookie.
// The cookie is never persisted by the caller.
func (c *Client) GetStudentProfile(rawCookie string) (*Student, error) {
	cookieVal := NormalizeCookie(rawCookie)
	if cookieVal == "" || strings.ContainsAny(cookieVal, "\r\n") {
		return nil, ErrInvalidCookie
	}

	reqURL := fmt.Sprintf("%s/micro-lms/students/me", c.baseURL)
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create cu student request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	req.AddCookie(&http.Cookie{Name: "bff.cookie", Value: cookieVal})

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAPIFailure, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrInvalidCookie
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cu lms returned unexpected status: %d", resp.StatusCode)
	}

	var student Student
	if err := json.NewDecoder(resp.Body).Decode(&student); err != nil {
		return nil, fmt.Errorf("failed to decode cu student profile: %w", err)
	}

	if strings.TrimSpace(student.ID) == "" {
		return nil, errors.New("empty student id in cu response")
	}
	if student.StudyStartYear == nil {
		return nil, ErrNotEnrolled
	}

	return &student, nil
}
