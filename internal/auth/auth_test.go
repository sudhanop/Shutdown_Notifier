package auth

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// testManager builds a manager with a throwaway test password so the real
// administrator password is never written into tests or fixtures.
func testManager(t *testing.T) *Manager {
	t.Helper()
	m := New()
	m.salt = []byte("0123456789abcdef")
	m.hash = pbkdf2SHA256([]byte("test-password-123"), m.salt, pbkdf2Iterations, pbkdf2KeyLen)
	return m
}

func TestPBKDF2Vector(t *testing.T) {
	// Known PBKDF2-HMAC-SHA256 vector, 1 iteration.
	got := pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32)
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if hex.EncodeToString(got) != want {
		t.Fatalf("PBKDF2 vector mismatch:\n got %x\nwant %s", got, want)
	}
}

func TestAdminHashIsWellFormed(t *testing.T) {
	m := New()
	if len(m.salt) != 16 {
		t.Fatalf("expected 16-byte salt, got %d bytes", len(m.salt))
	}
	if len(m.hash) != pbkdf2KeyLen {
		t.Fatalf("expected %d-byte hash, got %d bytes", pbkdf2KeyLen, len(m.hash))
	}
	if m.verifyPassword("") {
		t.Fatal("empty password must never verify")
	}
}

func TestLoginAndSessionLifecycle(t *testing.T) {
	m := testManager(t)
	token, err := m.Login("127.0.0.1", "sudhanop05@gmail.com", "test-password-123")
	if err != nil {
		t.Fatalf("expected login to succeed: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty session token")
	}
	if !m.Valid(token) {
		t.Fatal("new session should be valid")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: token})
	if !m.IsAuthenticated(req) {
		t.Fatal("request with session cookie should be authenticated")
	}
	m.Logout(token)
	if m.Valid(token) {
		t.Fatal("session should be invalid after logout")
	}

	// Expired sessions are rejected.
	token2, err := m.Login("127.0.0.1", AdminEmail, "test-password-123")
	if err != nil {
		t.Fatalf("second login: %v", err)
	}
	m.mu.Lock()
	m.sessions[token2] = m.now().Add(-time.Second)
	m.mu.Unlock()
	if m.Valid(token2) {
		t.Fatal("expired session should not be valid")
	}
}

func TestLoginRejectsWrongCredentials(t *testing.T) {
	m := testManager(t)
	cases := []struct{ email, password string }{
		{AdminEmail, "wrong"},
		{AdminEmail, ""},
		{"other@gmail.com", "test-password-123"},
		{AdminEmail, "TEST-PASSWORD-123"},
	}
	for i, c := range cases {
		if _, err := m.Login("10.0.0.1", c.email, c.password); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("case %d: expected ErrInvalidCredentials, got %v", i, err)
		}
	}
	// Email comparison ignores case and surrounding whitespace.
	if _, err := m.Login("10.0.0.9", "  SUDHANOP05@gmail.com ", "test-password-123"); err != nil {
		t.Fatalf("case-insensitive email should be accepted: %v", err)
	}
}

func TestLoginRateLimited(t *testing.T) {
	m := testManager(t)
	for i := 0; i < maxFailures; i++ {
		_, _ = m.Login("10.0.0.2", AdminEmail, "bad")
	}
	if _, err := m.Login("10.0.0.2", AdminEmail, "test-password-123"); !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("expected throttling after %d failures, got %v", maxFailures, err)
	}
	// Another IP is unaffected.
	if _, err := m.Login("10.0.0.3", AdminEmail, "test-password-123"); err != nil {
		t.Fatalf("other IP should still log in: %v", err)
	}
}
