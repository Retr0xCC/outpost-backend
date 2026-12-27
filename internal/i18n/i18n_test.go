package i18n_test

import (
	"strings"
	"testing"

	"github.com/Retr0xCC/outpost-backend/internal/i18n"
)

func TestResolveLanguage(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"ru", "ru"},
		{"ru-RU", "ru"},
		{"RU", "ru"},
		{"en", "en"},
		{"en-US", "en"},
		{"EN", "en"},
		{"de", "en"},
		{"fr", "en"},
		{"", "ru"},
		{"   ", "ru"},
	}

	for _, tc := range tests {
		got := i18n.ResolveLanguage(tc.input)
		if got != tc.expected {
			t.Errorf("ResolveLanguage(%q) = %q; want %q", tc.input, got, tc.expected)
		}
	}
}

func TestT(t *testing.T) {
	if got := i18n.T("ru", "btn_profile"); got != "👤 Профиль" {
		t.Errorf("unexpected ru profile button: %s", got)
	}
	if got := i18n.T("en", "btn_profile"); got != "👤 Profile" {
		t.Errorf("unexpected en profile button: %s", got)
	}
	if got := i18n.T("ru", "btn_login_approve"); got != "✅ Войти" {
		t.Errorf("unexpected ru btn_login_approve: %s", got)
	}
	if got := i18n.T("en", "btn_login_deny"); got != "❌ Deny" {
		t.Errorf("unexpected en btn_login_deny: %s", got)
	}

	ruGuest := i18n.T("ru", "guest_welcome", "Outpost Gateway", int64(123456789))
	if !strings.Contains(ruGuest, "Outpost Gateway") || !strings.Contains(ruGuest, "<code>123456789</code>") {
		t.Errorf("unexpected ru guest_welcome: %q", ruGuest)
	}
	if strings.Contains(ruGuest, "МИЭТ") {
		t.Errorf("guest_welcome should not contain university-specific branding: %q", ruGuest)
	}

	enAuth := i18n.T("en", "authorized_welcome", "Outpost Gateway", "IKTSS-11", "Retr0", "token123", "play.example.com:25565", "token123")
	if !strings.Contains(enAuth, "Outpost Gateway") || !strings.Contains(enAuth, "<code>/auth token123</code>") {
		t.Errorf("unexpected en authorized_welcome: %q", enAuth)
	}

	ruPush := i18n.T("ru", "login_push_prompt", "Retr0", "203.0.113.5")
	if !strings.Contains(ruPush, "<code>Retr0</code>") || !strings.Contains(ruPush, "<code>203.0.113.5</code>") {
		t.Errorf("unexpected ru login_push_prompt: %q", ruPush)
	}

	ruDetailedVer := i18n.T("ru", "status_online_detailed_ver", "play.example.com:25565", int64(14), "Pumpkin 26.4.1", 3, 20, "10с назад")
	if !strings.Contains(ruDetailedVer, "Pumpkin 26.4.1") || !strings.Contains(ruDetailedVer, "3 / 20") {
		t.Errorf("unexpected ru status_online_detailed_ver: %q", ruDetailedVer)
	}

	if missing := i18n.T("en", "non_existent_key"); missing != "non_existent_key" {
		t.Errorf("expected missing key returned directly, got: %s", missing)
	}
}
