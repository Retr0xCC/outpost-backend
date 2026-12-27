package mojang_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/mojang"
)

func TestCheckNickname_Found200(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/profiles/minecraft/Retr0" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Retr0"}`))
	}))
	defer ts.Close()

	client := mojang.NewClient(mojang.WithBaseURL(ts.URL))
	exists, err := client.CheckNickname("Retr0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists {
		t.Errorf("expected exists=true for HTTP 200, got false")
	}
}

func TestCheckNickname_NotFound204(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	client := mojang.NewClient(mojang.WithBaseURL(ts.URL))
	exists, err := client.CheckNickname("NonExistentNick")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exists {
		t.Errorf("expected exists=false for HTTP 204, got true")
	}
}

func TestCheckNickname_NotFound404(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	client := mojang.NewClient(mojang.WithBaseURL(ts.URL))
	exists, err := client.CheckNickname("NonExistentNick")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exists {
		t.Errorf("expected exists=false for HTTP 404, got true")
	}
}

func TestCheckNickname_ServerErrorFailOpen(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	client := mojang.NewClient(mojang.WithBaseURL(ts.URL))
	exists, err := client.CheckNickname("SomeNick")
	if err == nil {
		t.Fatalf("expected error on HTTP 500, got nil")
	}
	if exists {
		t.Errorf("expected exists=false on error (fail-open), got true")
	}
}

func TestCheckNickname_TimeoutFailOpen(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	httpClient := &http.Client{
		Timeout: 20 * time.Millisecond,
	}
	client := mojang.NewClient(
		mojang.WithBaseURL(ts.URL),
		mojang.WithHTTPClient(httpClient),
	)

	exists, err := client.CheckNickname("TimeoutNick")
	if err == nil {
		t.Fatalf("expected timeout error, got nil")
	}
	if exists {
		t.Errorf("expected exists=false on timeout error (fail-open), got true")
	}
}

func TestCheckNickname_PackageDefaultClient(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	testClient := mojang.NewClient(mojang.WithBaseURL(ts.URL))
	mojang.SetDefaultClient(testClient)
	defer mojang.SetDefaultClient(mojang.NewClient())

	exists, err := mojang.CheckNickname("SomePlayer")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !exists {
		t.Errorf("expected exists=true, got false")
	}
}
