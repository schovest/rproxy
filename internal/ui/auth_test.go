package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func newTestAuthenticator(t *testing.T) *Authenticator {
	t.Helper()
	auth, err := NewAuthenticator("admin", "s3cret")
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	return auth
}

func TestLoginIssuesVerifiableToken(t *testing.T) {
	auth := newTestAuthenticator(t)

	token, expires, err := auth.Login("203.0.113.7:1234", "admin", "s3cret")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
	if time.Until(expires) <= 0 {
		t.Fatalf("expiry %v is not in the future", expires)
	}
	if err := auth.Verify(token); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if parts := strings.Split(token, "."); len(parts) != 3 {
		t.Fatalf("token is not a JWT: %q", token)
	}
}

func TestLoginRejectsWrongCredentials(t *testing.T) {
	auth := newTestAuthenticator(t)

	for _, tc := range []struct{ user, pass string }{
		{"admin", "wrong"},
		{"root", "s3cret"},
		{"", ""},
	} {
		if _, _, err := auth.Login("203.0.113.7:1234", tc.user, tc.pass); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("Login(%q,%q) error = %v, want ErrInvalidCredentials", tc.user, tc.pass, err)
		}
	}
}

func TestVerifyRejectsTamperedForeignAndExpiredTokens(t *testing.T) {
	auth := newTestAuthenticator(t)
	token, _, err := auth.Login("203.0.113.7:1234", "admin", "s3cret")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	parts := strings.Split(token, ".")
	forged := parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2]))
	if err := auth.Verify(forged); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("forged signature error = %v", err)
	}
	if err := auth.Verify(parts[0] + "." + parts[1]); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("malformed token error = %v", err)
	}
	if err := auth.Verify(""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("empty token error = %v", err)
	}

	// A token from a different process (different secret) must not verify.
	other := newTestAuthenticator(t)
	if err := other.Verify(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("foreign token error = %v", err)
	}

	auth.setTTL(-time.Minute)
	expired, _, err := auth.Login("203.0.113.7:1234", "admin", "s3cret")
	if err != nil {
		t.Fatalf("Login with negative TTL: %v", err)
	}
	if err := auth.Verify(expired); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestRequiredOnlyForNonLoopbackClients(t *testing.T) {
	auth := newTestAuthenticator(t)

	loopback := []string{"127.0.0.1:5000", "127.8.9.10:1", "[::1]:80", "localhost:5000"}
	for _, addr := range loopback {
		if auth.Required(addr) {
			t.Fatalf("Required(%q) = true, want false", addr)
		}
	}
	for _, addr := range []string{"203.0.113.7:1", "192.168.1.10:8080", "10.0.0.5:1", "8.8.8.8:53"} {
		if !auth.Required(addr) {
			t.Fatalf("Required(%q) = false, want true", addr)
		}
	}

	disabled, err := NewAuthenticator("", "")
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	if disabled.Enabled() || disabled.Required("203.0.113.7:1") {
		t.Fatal("empty credentials must leave authentication disabled")
	}
	if _, _, err := disabled.Login("203.0.113.7:1", "", ""); !errors.Is(err, ErrAuthNotConfigured) {
		t.Fatalf("Login on disabled auth error = %v", err)
	}
}

func TestLoginLocksOutAfterRepeatedFailures(t *testing.T) {
	auth := newTestAuthenticator(t)
	const remote = "203.0.113.7:9999"

	for i := 0; i < loginMaxFailures; i++ {
		if _, _, err := auth.Login(remote, "admin", "bad"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d error = %v", i+1, err)
		}
	}
	if _, _, err := auth.Login(remote, "admin", "s3cret"); !errors.Is(err, ErrTooManyFailures) {
		t.Fatalf("locked out login error = %v", err)
	}
	// A different client is unaffected.
	if _, _, err := auth.Login("198.51.100.9:1", "admin", "s3cret"); err != nil {
		t.Fatalf("other client login error = %v", err)
	}
	// The lockout expires.
	auth.mu.Lock()
	auth.failures[clientKey(remote)].until = time.Now().Add(-time.Second)
	auth.mu.Unlock()
	if _, _, err := auth.Login(remote, "admin", "s3cret"); err != nil {
		t.Fatalf("login after lockout expiry error = %v", err)
	}
}

// The brute-force lock is per client, not per TCP connection: every request
// comes from a new source port, so keying on host:port would never trigger.
func TestLoginLockoutUsesIPNotPort(t *testing.T) {
	auth := newTestAuthenticator(t)

	for i := 0; i < loginMaxFailures; i++ {
		addr := fmt.Sprintf("203.0.113.9:%d", 40000+i)
		if _, _, err := auth.Login(addr, "admin", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d from %s = %v, want ErrInvalidCredentials", i+1, addr, err)
		}
	}

	if _, _, err := auth.Login("203.0.113.9:9999", "admin", "s3cret"); !errors.Is(err, ErrTooManyFailures) {
		t.Fatalf("sixth attempt from a new port = %v, want ErrTooManyFailures", err)
	}

	// A different client must not inherit the lock.
	if _, _, err := auth.Login("203.0.113.10:40000", "admin", "s3cret"); err != nil {
		t.Fatalf("unrelated client = %v, want success", err)
	}
}
