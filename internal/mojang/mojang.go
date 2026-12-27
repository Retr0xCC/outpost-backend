package mojang

import (
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"
)

const (
	// DefaultBaseURL points to the public Mojang API service.
	DefaultBaseURL = "https://api.mojang.com"
	// DefaultTimeout enforces strict 2.5s latency ceiling.
	DefaultTimeout = 2500 * time.Millisecond
)

// Client handles interaction with the Mojang API.
type Client struct {
	httpClient *http.Client
	baseURL    string
}

// Option configures a Client instance.
type Option func(*Client)

// WithBaseURL overrides the base URL (useful for testing).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = baseURL
	}
}

// WithHTTPClient overrides the underlying http.Client.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

// NewClient initializes a new Mojang API client.
func NewClient(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{
			Timeout: DefaultTimeout,
		},
		baseURL: DefaultBaseURL,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

var defaultClient = NewClient()

// SetDefaultClient replaces the package-level default client (primarily for testing).
func SetDefaultClient(c *Client) {
	defaultClient = c
}

// CheckNickname verifies if a Minecraft nickname exists in the Mojang/Microsoft database.
// Target: GET https://api.mojang.com/users/profiles/minecraft/{nick}
// HTTP 200 -> exists = true.
// HTTP 204 or 404 -> exists = false.
// Fail-Open: If network/timeout fails, logs a warning and returns exists = false, err
// so caller never blocks registration due to Mojang outages.
func CheckNickname(nick string) (bool, error) {
	return defaultClient.CheckNickname(nick)
}

// CheckNickname verifies nickname existence using the configured Client instance.
func (c *Client) CheckNickname(nick string) (bool, error) {
	reqURL := fmt.Sprintf("%s/users/profiles/minecraft/%s", c.baseURL, url.PathEscape(nick))
	req, err := http.NewRequest(http.MethodGet, reqURL, nil)
	if err != nil {
		log.Printf("[WARN] Failed to create Mojang request for nick %q: %v", nick, err)
		return false, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mc_outpost_backend/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		log.Printf("[WARN] Mojang API request failed for nick %q: %v", nick, err)
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}

	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return false, nil
	}

	err = fmt.Errorf("unexpected status %d from mojang api", resp.StatusCode)
	log.Printf("[WARN] Mojang API check for nick %q returned unexpected status: %v", nick, err)
	return false, err
}
