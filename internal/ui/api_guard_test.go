package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Cross-site "simple requests" must not be able to drive the API: browsers only
// allow those with non-JSON content types, so the API rejects anything else.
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
