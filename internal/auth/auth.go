// Package auth implements the single fixed administrator login and in-memory
// session management. There is intentionally no registration, password reset
// or password change endpoint: only the configured admin can sign in.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// AdminEmail is the only account allowed to sign in.
	AdminEmail = "sudhanop05@gmail.com"

	// Password verification parameters. The stored hash is derived with
	// PBKDF2-HMAC-SHA256 from the fixed administrator password; the plaintext
	// password is never stored in source, logs, or API responses.
	pbkdf2Iterations = 120000
	pbkdf2KeyLen     = 32
	adminSaltHex     = "d65042a6126a3f0dd7ea0e94dc65b72c"
	adminHashHex     = "9934f8957c7b5f6a5a513bd025134bc4227b2158ae6d0bb2235843e9cbd2c3f8"

	// CookieName is the HttpOnly session cookie.
	CookieName = "eb_session"
	sessionTTL = 7 * 24 * time.Hour

	// Simple login throttling per client IP.
	maxFailures   = 8
	failureWindow = 5 * time.Minute
)

var (
	// ErrInvalidCredentials is returned for a wrong email or password.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrTooManyAttempts is returned while a client IP is throttled.
	ErrTooManyAttempts = errors.New("too many failed login attempts; try again in a few minutes")
)

type Manager struct {
	mu       sync.Mutex
	sessions map[string]time.Time
	failures map[string][]time.Time
	now      func() time.Time
	salt     []byte
	hash     []byte
}

// New creates an auth manager with the fixed administrator account.
func New() *Manager {
	salt, _ := hex.DecodeString(adminSaltHex)
	hash, _ := hex.DecodeString(adminHashHex)
	return &Manager{
		sessions: make(map[string]time.Time),
		failures: make(map[string][]time.Time),
		now:      time.Now,
		salt:     salt,
		hash:     hash,
	}
}

// Email returns the administrator email.
func (m *Manager) Email() string { return AdminEmail }

// Login validates credentials and, on success, creates a session token.
// Failed attempts are rate-limited per client IP.
func (m *Manager) Login(ip, email, password string) (string, error) {
	m.mu.Lock()
	m.pruneFailuresLocked(ip)
	if len(m.failures[ip]) >= maxFailures {
		m.mu.Unlock()
		return "", ErrTooManyAttempts
	}
	m.mu.Unlock()

	okEmail := strings.EqualFold(strings.TrimSpace(email), AdminEmail)
	okPass := m.verifyPassword(password)

	if !okEmail || !okPass {
		m.mu.Lock()
		m.failures[ip] = append(m.failures[ip], m.now())
		m.mu.Unlock()
		return "", ErrInvalidCredentials
	}

	token := newToken()
	m.mu.Lock()
	delete(m.failures, ip)
	m.pruneSessionsLocked()
	m.sessions[token] = m.now().Add(sessionTTL)
	m.mu.Unlock()
	return token, nil
}

// Valid reports whether a session token is currently active.
func (m *Manager) Valid(token string) bool {
	if token == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	exp, ok := m.sessions[token]
	if !ok {
		return false
	}
	if !m.now().Before(exp) {
		delete(m.sessions, token)
		return false
	}
	return true
}

// Logout invalidates a session token.
func (m *Manager) Logout(token string) {
	if token == "" {
		return
	}
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}

// TokenFromRequest reads the session token from the request cookie.
func TokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// IsAuthenticated reports whether the request carries a valid session.
func (m *Manager) IsAuthenticated(r *http.Request) bool {
	return m.Valid(TokenFromRequest(r))
}

// SessionCookie builds the login cookie. It is HttpOnly and SameSite=Lax.
// Secure is set when the request arrived over HTTPS (directly or via proxy).
func SessionCookie(r *http.Request, token string) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   int(sessionTTL.Seconds()),
	}
}

// ClearCookie builds a cookie that expires the session cookie immediately.
func ClearCookie(r *http.Request) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   -1,
	}
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (m *Manager) pruneFailuresLocked(ip string) {
	cutoff := m.now().Add(-failureWindow)
	kept := m.failures[ip][:0]
	for _, t := range m.failures[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(m.failures, ip)
		return
	}
	m.failures[ip] = kept
}

func (m *Manager) pruneSessionsLocked() {
	now := m.now()
	for token, exp := range m.sessions {
		if !now.Before(exp) {
			delete(m.sessions, token)
		}
	}
}

func newToken() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		// Fall back to a hash of time + constant; practically unreachable.
		sum := sha256.Sum256([]byte(time.Now().UTC().String()))
		return hex.EncodeToString(sum[:])
	}
	return hex.EncodeToString(buf)
}

func (m *Manager) verifyPassword(password string) bool {
	if len(password) == 0 || len(password) > 256 || len(m.salt) == 0 || len(m.hash) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), m.salt, pbkdf2Iterations, len(m.hash))
	return subtle.ConstantTimeCompare(got, m.hash) == 1
}

// pbkdf2SHA256 implements PBKDF2 (RFC 2898) with HMAC-SHA256 using only the
// standard library, so the project keeps zero external dependencies.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var blockIdx [4]byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(blockIdx[:], uint32(block))
		mac.Write(blockIdx[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}
