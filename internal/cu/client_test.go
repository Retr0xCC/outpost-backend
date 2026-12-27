package cu_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Retr0xCC/outpost-backend/internal/cu"
)

func TestNormalizeCookie(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"abc123", "abc123"},
		{"  bff.cookie=abc123  ", "abc123"},
		{`bff.cookie="abc123"`, "abc123"},
		{"foo=1; bff.cookie=xyz_999; bar=2", "xyz_999"},
		{"Cookie: bff.cookie=tok42", "tok42"},
	}
	for _, tc := range cases {
		if got := cu.NormalizeCookie(tc.in); got != tc.want {
			t.Errorf("NormalizeCookie(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGetStudentProfile_Success(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/micro-lms/students/me" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		cookie, err := r.Cookie("bff.cookie")
		if err != nil || cookie.Value != "secret-session-cookie" {
			t.Errorf("expected bff.cookie=secret-session-cookie, got %v (err=%v)", cookie, err)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "550e8400-e29b-41d4-a716-446655440000",
			"lastName": "Иванов",
			"firstName": "Иван",
			"middleName": "Иванович",
			"universityEmail": "i.ivanov@edu.centraluniversity.ru",
			"timeAccount": "i.ivanov",
			"studyStartYear": 2024,
			"studyLevel": "Bachelor",
			"lateDaysBalance": 50
		}`))
	}))
	defer ts.Close()

	client := cu.NewClient(cu.WithBaseURL(ts.URL))
	student, err := client.GetStudentProfile("bff.cookie=secret-session-cookie")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if student.ExternalID() != "cu:550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("unexpected ExternalID: %q", student.ExternalID())
	}
	if student.FullName() != "Иванов Иван Иванович" {
		t.Errorf("unexpected FullName: %q", student.FullName())
	}
	if student.StudyGroupTag() != "ЦУ-24" {
		t.Errorf("expected tag 'ЦУ-24', got %q", student.StudyGroupTag())
	}
}

func TestGetStudentProfile_MasterTag(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "uuid-master",
			"lastName": "Петрова",
			"firstName": "Анна",
			"middleName": null,
			"universityEmail": "a.petrova@edu.centraluniversity.ru",
			"timeAccount": "a.petrova",
			"studyStartYear": 2025,
			"studyLevel": "Master"
		}`))
	}))
	defer ts.Close()

	client := cu.NewClient(cu.WithBaseURL(ts.URL))
	student, err := client.GetStudentProfile("tok")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if student.StudyGroupTag() != "ЦУ-25М" {
		t.Errorf("expected tag 'ЦУ-25М', got %q", student.StudyGroupTag())
	}
	if student.FullName() != "Петрова Анна" {
		t.Errorf("expected FullName 'Петрова Анна', got %q", student.FullName())
	}
}

func TestGetStudentProfile_NotEnrolled(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id": "uuid-guest",
			"lastName": "Гость",
			"firstName": "Тест",
			"studyStartYear": null,
			"studyLevel": "Bachelor"
		}`))
	}))
	defer ts.Close()

	client := cu.NewClient(cu.WithBaseURL(ts.URL))
	_, err := client.GetStudentProfile("tok")
	if !errors.Is(err, cu.ErrNotEnrolled) {
		t.Fatalf("expected ErrNotEnrolled, got %v", err)
	}
}

func TestGetStudentProfile_InvalidCookie401(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()

	client := cu.NewClient(cu.WithBaseURL(ts.URL))
	_, err := client.GetStudentProfile("bad-cookie")
	if !errors.Is(err, cu.ErrInvalidCookie) {
		t.Fatalf("expected ErrInvalidCookie, got %v", err)
	}
}

func TestGetStudentProfile_NetworkFailure(t *testing.T) {
	client := cu.NewClient(
		cu.WithBaseURL("http://127.0.0.1:59998"),
		cu.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}),
	)
	_, err := client.GetStudentProfile("tok")
	if !errors.Is(err, cu.ErrAPIFailure) {
		t.Fatalf("expected ErrAPIFailure, got %v", err)
	}
}
