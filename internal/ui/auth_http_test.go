package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"rproxy/internal/config"
	"rproxy/internal/daemon"
)

const remoteClient = "203.0.113.7:4321"

func newAuthedHandler(t *testing.T) *WebServer {
	t.Helper()
	cfg := &config.Config{Server: config.ServerConfig{AuthUsername: "admin", AuthPassword: "s3cret"}}
	d := daemon.New(cfg)
	app := NewApp(cfg, "test")
	app.daemon = d
	t.Cleanup(app.cancel)

	ws := NewWebServer(NewRuleService(d, app), NewStatsService(d, app), NewLogService(app), NewSystemService(d, app), app)
	auth, err := NewAuthenticator(cfg.Server.AuthUsername, cfg.Server.AuthPassword)
	if err != nil {
		t.Fatalf("NewAuthenticator: %v", err)
	}
	ws.SetAuth(auth)
	return ws
}

func doJSON(t *testing.T, h http.Handler, remote, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = remote
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginForToken(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := doJSON(t, h, remoteClient, loginPath, `["admin","s3cret"]`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Result loginResult `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if out.Result.Token == "" {
		t.Fatal("login returned an empty token")
	}
	return out.Result.Token
}

func TestAPIRequiresTokenFromNonLoopback(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	rec := doJSON(t, h, remoteClient, "/api/RuleService/ListRules", `[]`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("401 response is missing WWW-Authenticate")
	}

	token := loginForToken(t, h)
	rec = doJSON(t, h, remoteClient, "/api/RuleService/ListRules", `[]`, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status with token = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestLoopbackSkipsAuthentication(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	for _, remote := range []string{"127.0.0.1:5000", "[::1]:5000"} {
		rec := doJSON(t, h, remote, "/api/RuleService/ListRules", `[]`, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("loopback %s status = %d, want 200", remote, rec.Code)
		}
	}
}

func TestLoginFailureDoesNotRevealWhichFieldIsWrong(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	rec := doJSON(t, h, remoteClient, loginPath, `["admin","wrong"]`, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "invalid username or password") {
		t.Fatalf("unexpected error body %s", body)
	}
}

func TestLoginIsRateLimitedPerClient(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	for i := 0; i < loginMaxFailures; i++ {
		if rec := doJSON(t, h, remoteClient, loginPath, `["admin","bad"]`, ""); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d", i+1, rec.Code)
		}
	}
	rec := doJSON(t, h, remoteClient, loginPath, `["admin","s3cret"]`, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked out status = %d, want 429", rec.Code)
	}
}

func TestAuthStatusReportsRequirement(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	decode := func(rec *httptest.ResponseRecorder) authStatusResult {
		t.Helper()
		var out struct {
			Result authStatusResult `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode auth status: %v", err)
		}
		return out.Result
	}

	status := decode(doJSON(t, h, remoteClient, authStatusPath, `[]`, ""))
	if !status.Required || status.Authenticated {
		t.Fatalf("non-loopback status = %+v", status)
	}
	token := loginForToken(t, h)
	status = decode(doJSON(t, h, remoteClient, authStatusPath, `[]`, token))
	if !status.Required || !status.Authenticated {
		t.Fatalf("authenticated status = %+v", status)
	}
	status = decode(doJSON(t, h, "127.0.0.1:5000", authStatusPath, `[]`, ""))
	if status.Required || !status.Authenticated {
		t.Fatalf("loopback status = %+v", status)
	}
}

func TestTokenFromRequestReadsHeaderAndQuery(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/ws?token=query-token", nil)
	req.Header.Set("Authorization", "Bearer header-token")
	if got := tokenFromRequest(req); got != "header-token" {
		t.Fatalf("tokenFromRequest = %q, want header-token", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/ws?token=query-token", nil)
	if got := tokenFromRequest(req); got != "query-token" {
		t.Fatalf("tokenFromRequest = %q, want query-token", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/ws", nil)
	if got := tokenFromRequest(req); got != "" {
		t.Fatalf("tokenFromRequest = %q, want empty", got)
	}
}

func TestGuardOnlyWhitelistsAuthEndpoints(t *testing.T) {
	h := newAuthedHandler(t).Handler()

	if rec := doJSON(t, h, remoteClient, "/api/RuleService/ListRules", `[]`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("ListRules status = %d, want 401", rec.Code)
	}
	if rec := doJSON(t, h, remoteClient, authStatusPath, `[]`, ""); rec.Code != http.StatusOK {
		t.Fatalf("AuthStatus status = %d, want 200", rec.Code)
	}
	if rec := doJSON(t, h, remoteClient, loginPath, `["admin","wrong"]`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("Login status = %d, want 401 (not blocked by the guard)", rec.Code)
	}
}
