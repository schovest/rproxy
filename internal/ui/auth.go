package ui

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	// defaultTokenTTL is how long a login token stays valid. The signing secret
	// is regenerated on every start, so restarting also invalidates tokens.
	defaultTokenTTL = 12 * time.Hour

	// loginMaxFailures consecutive failures lock a client for loginFailureWindow.
	loginMaxFailures    = 5
	loginFailureWindow  = 30 * time.Second
	tokenHeaderPrefix   = "Bearer "
	tokenQueryParameter = "token"
)

var (
	// ErrInvalidCredentials is returned when the username or password is wrong.
	ErrInvalidCredentials = errors.New("invalid username or password")
	// ErrInvalidToken is returned for malformed, tampered, foreign or expired tokens.
	ErrInvalidToken = errors.New("invalid or expired token")
	// ErrTooManyFailures is returned while a client is locked out after repeated failures.
	ErrTooManyFailures = errors.New("too many failed login attempts")
	// ErrAuthNotConfigured is returned when no credentials are set in the config.
	ErrAuthNotConfigured = errors.New("authentication is not configured")
)

// tokenClaims is the JWT payload. The header is fixed to HS256 and is never
// trusted for algorithm selection, so a forged "none" token cannot pass.
type tokenClaims struct {
	Subject   string `json:"sub"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

type failureState struct {
	count int
	until time.Time
}

// Authenticator issues and verifies the HS256 JWT used by the Web API.
// The signing secret is random per process, so tokens die with the daemon.
type Authenticator struct {
	username string
	password string
	secret   []byte
	ttl      time.Duration

	mu       sync.Mutex
	failures map[string]*failureState
}

// NewAuthenticator builds an authenticator from the configured credentials.
// Empty credentials leave authentication disabled (Enabled reports false).
func NewAuthenticator(username, password string) (*Authenticator, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate auth secret: %w", err)
	}
	return &Authenticator{
		username: username,
		password: password,
		secret:   secret,
		ttl:      defaultTokenTTL,
		failures: make(map[string]*failureState),
	}, nil
}

// Enabled reports whether credentials are configured.
func (a *Authenticator) Enabled() bool {
	return a != nil && a.username != "" && a.password != ""
}

// Username returns the configured user name ("" when disabled).
func (a *Authenticator) Username() string {
	if a == nil {
		return ""
	}
	return a.username
}

// Required reports whether a request from remoteAddr must carry a token.
// Loopback clients are always trusted, which keeps local CLI work and the
// desktop window working without a login.
func (a *Authenticator) Required(remoteAddr string) bool {
	return a.Enabled() && !IsLoopbackAddr(remoteAddr)
}

// IsLoopbackAddr reports whether a net.Addr string (host:port) is loopback.
func IsLoopbackAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return strings.EqualFold(host, "localhost")
}

// clientKey reduces a host:port address to the host, so the brute-force lock
// survives the new source port every TCP connection uses.
func clientKey(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return strings.Trim(host, "[]")
}

// Login validates credentials for a client and returns a signed token.
func (a *Authenticator) Login(remoteAddr, username, password string) (string, time.Time, error) {
	if !a.Enabled() {
		return "", time.Time{}, ErrAuthNotConfigured
	}
	if err := a.checkLock(clientKey(remoteAddr)); err != nil {
		return "", time.Time{}, err
	}
	if !constantTimeEqual(username, a.username) || !constantTimeEqual(password, a.password) {
		a.noteFailure(clientKey(remoteAddr))
		return "", time.Time{}, ErrInvalidCredentials
	}
	a.resetFailures(clientKey(remoteAddr))

	token, expires, err := a.issue(username)
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// Verify checks a token's signature and expiry.
func (a *Authenticator) Verify(token string) error {
	if a == nil || token == "" {
		return ErrInvalidToken
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ErrInvalidToken
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return ErrInvalidToken
	}
	if !hmac.Equal(signature, a.sign(parts[0]+"."+parts[1])) {
		return ErrInvalidToken
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ErrInvalidToken
	}
	var claims tokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ErrInvalidToken
	}
	if claims.Subject != a.username {
		return ErrInvalidToken
	}
	if time.Now().Unix() >= claims.ExpiresAt {
		return ErrInvalidToken
	}
	return nil
}

// setTTL exists for tests that need to exercise expiry.
func (a *Authenticator) setTTL(ttl time.Duration) {
	a.ttl = ttl
}

func (a *Authenticator) issue(subject string) (string, time.Time, error) {
	now := time.Now()
	expires := now.Add(a.ttl)
	payload, err := json.Marshal(tokenClaims{
		Subject:   subject,
		IssuedAt:  now.Unix(),
		ExpiresAt: expires.Unix(),
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("encode token: %w", err)
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	signingInput := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	token := signingInput + "." + base64.RawURLEncoding.EncodeToString(a.sign(signingInput))
	return token, expires, nil
}

func (a *Authenticator) sign(input string) []byte {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(input))
	return mac.Sum(nil)
}

func (a *Authenticator) checkLock(remoteAddr string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := a.failures[remoteAddr]
	if state == nil || state.until.IsZero() {
		return nil
	}
	if remaining := time.Until(state.until); remaining > 0 {
		return fmt.Errorf("%w: retry in %s", ErrTooManyFailures, remaining.Round(time.Second))
	}
	delete(a.failures, remoteAddr)
	return nil
}

func (a *Authenticator) noteFailure(remoteAddr string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := a.failures[remoteAddr]
	if state == nil {
		state = &failureState{}
		a.failures[remoteAddr] = state
	}
	state.count++
	if state.count >= loginMaxFailures {
		state.until = time.Now().Add(loginFailureWindow)
		state.count = 0
	}
}

func (a *Authenticator) resetFailures(remoteAddr string) {
	a.mu.Lock()
	delete(a.failures, remoteAddr)
	a.mu.Unlock()
}

// constantTimeEqual compares two secrets without leaking their length or prefix.
func constantTimeEqual(got, want string) bool {
	gotHash := sha256.Sum256([]byte(got))
	wantHash := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(gotHash[:], wantHash[:]) == 1
}
