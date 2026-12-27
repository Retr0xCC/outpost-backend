package orioks_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/orioks"
)

func TestAuthenticate_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"token":"0123456789abcdef0123456789abcdef"}`))
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	token, err := client.Authenticate("8120843", "correct:password:with:colons")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "0123456789abcdef0123456789abcdef" {
		t.Errorf("expected token '0123456789abcdef0123456789abcdef', got %q", token)
	}
}

func TestAuthenticate_InvalidCredentials401(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	_, err := client.Authenticate("8120843", "wrong_password")
	if err == nil {
		t.Fatal("expected error on 401, got nil")
	}

	// Must strictly be ErrInvalidCredentials
	if !errors.Is(err, orioks.ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}

	// Must NEVER be ErrTokenLimitExceeded
	if errors.Is(err, orioks.ErrTokenLimitExceeded) {
		t.Errorf("wrong password must NOT trigger ErrTokenLimitExceeded!")
	}
}

func TestAuthenticate_TokenLimitExceeded403(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	_, err := client.Authenticate("8120843", "password")
	if err == nil {
		t.Fatal("expected error on 403, got nil")
	}

	if !errors.Is(err, orioks.ErrTokenLimitExceeded) {
		t.Errorf("expected ErrTokenLimitExceeded on 403, got %v", err)
	}
	if errors.Is(err, orioks.ErrInvalidCredentials) {
		t.Errorf("token limit must NOT trigger ErrInvalidCredentials!")
	}
}

func TestAuthenticate_ServerError500(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	_, err := client.Authenticate("8120843", "password")
	if err == nil {
		t.Fatal("expected error on 500, got nil")
	}

	if errors.Is(err, orioks.ErrInvalidCredentials) {
		t.Errorf("server error 500 must not be classified as ErrInvalidCredentials")
	}
	if errors.Is(err, orioks.ErrTokenLimitExceeded) {
		t.Errorf("server error 500 must not be classified as ErrTokenLimitExceeded")
	}
}

func TestAuthenticate_NetworkFailure(t *testing.T) {
	client := orioks.NewClient(
		orioks.WithBaseURL("http://127.0.0.1:59999"), // non-existent local port
		orioks.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}),
	)

	_, err := client.Authenticate("8120843", "password")
	if err == nil {
		t.Fatal("expected network failure, got nil")
	}

	if !errors.Is(err, orioks.ErrAPIFailure) {
		t.Errorf("expected ErrAPIFailure, got %v", err)
	}
}

func TestGetStudentProfile_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"record_book_id": 8120843,
			"full_name": "Иванов Иван Иванович",
			"group": "ИКТСС-11",
			"course": 2,
			"department": "ИТС"
		}`))
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	student, err := client.GetStudentProfile("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if student.RecordBookID != 8120843 {
		t.Errorf("expected RecordBookID 8120843, got %d", student.RecordBookID)
	}
	if student.FullName != "Иванов Иван Иванович" {
		t.Errorf("expected FullName 'Иванов Иван Иванович', got %q", student.FullName)
	}
	if student.GetRecordBookString() != "8120843" {
		t.Errorf("expected GetRecordBookString() '8120843', got %q", student.GetRecordBookString())
	}
}

func TestGetStudentProfile_InvalidToken(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	_, err := client.GetStudentProfile("invalid-token")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, orioks.ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken, got %v", err)
	}
}

func TestRevokeToken_SuccessWithProofOfDeath(t *testing.T) {
	probeChecked := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/student/tokens/0123456789abcdef0123456789abcdef" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"info":"Token deleted"}`))
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/student" {
			probeChecked = true
			w.WriteHeader(http.StatusUnauthorized) // Proof of death confirmed
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	err := client.RevokeToken("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !probeChecked {
		t.Errorf("expected active probe to verify token death, but probe was not called")
	}
}

func TestRevokeTokenWithRetry_RecoversFromTransient502(t *testing.T) {
	deleteCalls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleteCalls++
			if deleteCalls == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/student" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer ts.Close()

	client := orioks.NewClient(orioks.WithBaseURL(ts.URL))
	if err := client.RevokeTokenWithRetry("0123456789abcdef0123456789abcdef", 3); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if deleteCalls != 2 {
		t.Fatalf("expected 2 delete attempts, got %d", deleteCalls)
	}
}
