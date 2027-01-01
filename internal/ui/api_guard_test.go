package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A request with too few positional arguments must fail loudly: the dispatch
// layer used to return an empty success body, so a mistyped curl looked fine.
func TestAPIReturns400ForMissingArguments(t *testing.T) {
	h := plainHandler(t)

	rec := doJSON(t, h, "127.0.0.1:5555", "/api/RuleService/AddRule", `[]`, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("AddRule no args status = %d, want 400 (body %s)", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "expects at least 6") {
		t.Fatalf("body = %s, want it to name the expected argument count", rec.Body.String())
	}

	if rec := doJSON(t, h, "127.0.0.1:5555", "/api/RuleService/RemoveRule", `[]`, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("RemoveRule no args status = %d, want 400", rec.Code)
	}
}

// Cross-site "simple requests" must not be able to drive the API: browsers only
// allow those with non-JSON content types, so the API rejects anything else.
// plainHandler builds the API handler without authentication enabled.
func plainHandler(t *testing.T) http.Handler {
	t.Helper()
	app, _, _ := newTestServer(t)
	return NewWebServer(NewRuleService(app.daemon, app), NewStatsService(app.daemon, app), NewLogService(app), NewSystemService(app.daemon, app), app).Handler()
}

func TestAPIRejectsNonJSONContentType(t *testing.T) {
	app, _, _ := newTestServer(t)
	srv := httptest.NewServer(NewWebServer(NewRuleService(app.daemon, app), NewStatsService(app.daemon, app), NewLogService(app), NewSystemService(app.daemon, app), app).Handler())
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/RuleService/ListRules", strings.NewReader("[]"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnsupportedMediaType)
	}
}

// The API is same-origin only; a wildcard CORS header would let any site read it.
func TestAPIDoesNotSendWildcardCORS(t *testing.T) {
	app, _, _ := newTestServer(t)
	srv := httptest.NewServer(NewWebServer(NewRuleService(app.daemon, app), NewStatsService(app.daemon, app), NewLogService(app), NewSystemService(app.daemon, app), app).Handler())
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/RuleService/ListRules", strings.NewReader("[]"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}
