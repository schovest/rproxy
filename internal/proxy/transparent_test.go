package proxy

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestRewriteRefererValue(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		public   string
		upstream string
		want     string
	}{
		{
			name:     "same origin rewritten preserving path and query",
			value:    "http://proxy.example:8080/page?q=1",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "https://upstream.example/page?q=1",
		},
		{
			name:     "default port matches",
			value:    "http://proxy.example/page",
			public:   "http://proxy.example:80",
			upstream: "https://upstream.example",
			want:     "https://upstream.example/page",
		},
		{
			name:     "different port left alone",
			value:    "http://proxy.example/page",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "http://proxy.example/page",
		},
		{
			name:     "external referer left alone",
			value:    "https://other.example/page",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "https://other.example/page",
		},
		{
			name:     "relative referer left alone",
			value:    "/page",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "/page",
		},
		{
			name:     "upstream port preserved",
			value:    "http://proxy.example:8080/a",
			public:   "http://proxy.example:8080",
			upstream: "http://upstream.local:9000",
			want:     "http://upstream.local:9000/a",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rewriteRefererValue(tt.value, mustURL(t, tt.public), mustURL(t, tt.upstream))
			if got != tt.want {
				t.Fatalf("rewriteRefererValue(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestRewriteOriginValue(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		public   string
		upstream string
		want     string
	}{
		{
			name:     "same origin rewritten",
			value:    "http://proxy.example:8080",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "https://upstream.example",
		},
		{
			name:     "default port matches",
			value:    "https://proxy.example",
			public:   "https://proxy.example:443",
			upstream: "http://upstream.local:9000",
			want:     "http://upstream.local:9000",
		},
		{
			name:     "external origin left alone",
			value:    "https://other.example",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "https://other.example",
		},
		{
			name:     "different port left alone",
			value:    "http://proxy.example:9999",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "http://proxy.example:9999",
		},
		{
			name:     "null origin left alone",
			value:    "null",
			public:   "http://proxy.example:8080",
			upstream: "https://upstream.example",
			want:     "null",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rewriteOriginValue(tt.value, mustURL(t, tt.public), mustURL(t, tt.upstream))
			if got != tt.want {
				t.Fatalf("rewriteOriginValue(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestRewriteLocationValue(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		upstream string
		public   string
		want     string
	}{
		{
			name:     "upstream origin rewritten",
			value:    "https://baidu.com/redirect?test=1",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "http://127.0.0.1:80/redirect?test=1",
		},
		{
			name:     "default port matches",
			value:    "https://baidu.com:443/x",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "http://127.0.0.1:80/x",
		},
		{
			name:     "protocol relative location rewritten",
			value:    "//baidu.com/x",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "http://127.0.0.1:80/x",
		},
		{
			name:     "external location left alone",
			value:    "https://other.example/x",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "https://other.example/x",
		},
		{
			name:     "different scheme/port left alone",
			value:    "http://baidu.com/x",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "http://baidu.com/x",
		},
		{
			name:     "relative location left alone",
			value:    "/x",
			upstream: "https://baidu.com",
			public:   "http://127.0.0.1:80",
			want:     "/x",
		},
		{
			name:     "public https preserved",
			value:    "https://upstream.example/x",
			upstream: "https://upstream.example",
			public:   "https://proxy.example",
			want:     "https://proxy.example/x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rewriteLocationValue(tt.value, mustURL(t, tt.upstream), mustURL(t, tt.public))
			if got != tt.want {
				t.Fatalf("rewriteLocationValue(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestRewriteSetCookieValue(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		public string
		want   string
	}{
		{
			name:   "ip public host removes domain and secure",
			value:  "sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly",
			public: "http://127.0.0.1:8080",
			want:   "sid=1; Path=/; HttpOnly",
		},
		{
			name:   "domain public host rewrites domain and removes secure on http",
			value:  "sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly",
			public: "http://app.example.com",
			want:   "sid=1; Path=/; Domain=.app.example.com; HttpOnly",
		},
		{
			name:   "https public host keeps secure and rewrites domain",
			value:  "sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly",
			public: "https://app.example.com",
			want:   "sid=1; Path=/; Domain=.app.example.com; Secure; HttpOnly",
		},
		{
			name:   "localhost removes domain",
			value:  "sid=1; Domain=upstream.example; Path=/",
			public: "http://localhost:8080",
			want:   "sid=1; Path=/",
		},
		{
			name:   "host-only cookie unchanged except secure",
			value:  "sid=1; Path=/; Secure",
			public: "http://app.example.com",
			want:   "sid=1; Path=/",
		},
		{
			name:   "samesite and httponly preserved",
			value:  "sid=1; Domain=upstream.example; Path=/; SameSite=None; HttpOnly",
			public: "https://app.example.com",
			want:   "sid=1; Domain=app.example.com; Path=/; SameSite=None; HttpOnly",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rewriteSetCookieValue(tt.value, mustURL(t, tt.public))
			if got != tt.want {
				t.Fatalf("rewriteSetCookieValue(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestHTTPProxyTransparentRequestHeaders(t *testing.T) {
	var got http.Header
	var gotHost string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		gotHost = r.Host
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	addr, stop := startTransparentProxy(t, "https://upstream.example", upstreamTestTransport(upstream), RewriteConfig{
		Referer: true, Origin: true, Location: true, Cookie: true,
	})
	defer stop()

	req, _ := http.NewRequest("GET", "http://"+addr+"/page?q=1", nil)
	req.Host = "proxy.example:8080"
	req.Header.Set("Referer", "http://proxy.example:8080/page?q=1")
	req.Header.Set("Origin", "http://proxy.example:8080")
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	req.Header.Set("X-Forwarded-Host", "proxy.example:8080")
	req.Header.Set("X-Forwarded-Proto", "http")
	req.Header.Set("Forwarded", "for=1.2.3.4;host=proxy.example:8080;proto=http")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if gotHost != "upstream.example" {
		t.Fatalf("upstream Host = %q, want upstream.example", gotHost)
	}
	if got := got.Get("Referer"); got != "https://upstream.example/page?q=1" {
		t.Fatalf("upstream Referer = %q", got)
	}
	if got := got.Get("Origin"); got != "https://upstream.example" {
		t.Fatalf("upstream Origin = %q", got)
	}
	if got := got.Values("X-Forwarded-For"); len(got) != 1 || got[0] != "1.2.3.4" {
		t.Fatalf("upstream X-Forwarded-For = %v, want [1.2.3.4] (must not append)", got)
	}
	if got := got.Get("X-Forwarded-Host"); got != "proxy.example:8080" {
		t.Fatalf("upstream X-Forwarded-Host = %q", got)
	}
	if got := got.Get("X-Forwarded-Proto"); got != "http" {
		t.Fatalf("upstream X-Forwarded-Proto = %q", got)
	}
	if got := got.Get("Forwarded"); got != "for=1.2.3.4;host=proxy.example:8080;proto=http" {
		t.Fatalf("upstream Forwarded = %q", got)
	}
}

func TestHTTPProxyXForwardedForAbsentStaysAbsent(t *testing.T) {
	var got http.Header
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	addr, stop := startTransparentProxy(t, "https://upstream.example", upstreamTestTransport(upstream), RewriteConfig{})
	defer stop()

	req, _ := http.NewRequest("GET", "http://"+addr+"/", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	if _, ok := got["X-Forwarded-For"]; ok {
		t.Fatalf("X-Forwarded-For was injected: %v", got["X-Forwarded-For"])
	}
}

func TestHTTPProxyTransparentResponseHeaders(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://upstream.example/redirect?test=1")
		w.Header().Add("Set-Cookie", "sid=1; Path=/; Domain=.upstream.example; Secure; HttpOnly")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()

	addr, stop := startTransparentProxy(t, "https://upstream.example", upstreamTestTransport(upstream), RewriteConfig{
		Referer: true, Origin: true, Location: true, Cookie: true,
	})
	defer stop()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, _ := http.NewRequest("GET", "http://"+addr+"/old", nil)
	req.Host = "proxy.example:8080"
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	if got := resp.Header.Get("Location"); got != "http://proxy.example:8080/redirect?test=1" {
		t.Fatalf("Location = %q", got)
	}
	if got := resp.Header.Get("Set-Cookie"); got != "sid=1; Path=/; Domain=.proxy.example; HttpOnly" {
		t.Fatalf("Set-Cookie = %q", got)
	}
}

func TestHTTPProxyTransparentDisabled(t *testing.T) {
	var got http.Header
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Header().Set("Location", "https://upstream.example/next")
		w.Header().Add("Set-Cookie", "sid=1; Domain=.upstream.example; Secure")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()

	addr, stop := startTransparentProxy(t, "https://upstream.example", upstreamTestTransport(upstream), RewriteConfig{})
	defer stop()

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, _ := http.NewRequest("GET", "http://"+addr+"/", nil)
	req.Host = "proxy.example:8080"
	req.Header.Set("Referer", "http://proxy.example:8080/page")
	req.Header.Set("Origin", "http://proxy.example:8080")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()

	if got.Get("Referer") != "http://proxy.example:8080/page" {
		t.Fatalf("Referer changed with rewrite disabled: %q", got.Get("Referer"))
	}
	if got.Get("Origin") != "http://proxy.example:8080" {
		t.Fatalf("Origin changed with rewrite disabled: %q", got.Get("Origin"))
	}
	if got := resp.Header.Get("Location"); got != "https://upstream.example/next" {
		t.Fatalf("Location changed with rewrite disabled: %q", got)
	}
	if got := resp.Header.Get("Set-Cookie"); got != "sid=1; Domain=.upstream.example; Secure" {
		t.Fatalf("Set-Cookie changed with rewrite disabled: %q", got)
	}
}

// ── helpers ──────────────────────────────────────────────

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("url.Parse(%q): %v", raw, err)
	}
	return u
}

// upstreamTestTransport dials a real httptest server while keeping the
// configured upstream Host (e.g. https://upstream.example) for Host/SNI.
func upstreamTestTransport(upstream *httptest.Server) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
			MinVersion:         tls.VersionTLS12,
		},
	}
}

func startTransparentProxy(t *testing.T, upstreamURL string, transport *http.Transport, cfg RewriteConfig) (string, func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &HTTPProxy{
		Name:      "transparent-test",
		LocalAddr: listener.Addr().String(),
		Upstream:  upstreamURL,
		Transport: transport,
		Rewrite:   cfg,
	}
	go func() {
		_ = p.Serve(ctx, listener)
	}()
	time.Sleep(50 * time.Millisecond)
	return listener.Addr().String(), func() {
		cancel()
		_ = p.Close()
	}
}

func TestUpstreamHTTPOrigin(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"ws://upstream.example/ws", "http://upstream.example"},
		{"wss://upstream.example/ws", "https://upstream.example"},
		{"http://upstream.example", "http://upstream.example"},
		{"https://upstream.example", "https://upstream.example"},
	}
	for _, tt := range tests {
		got := upstreamHTTPOrigin(mustURL(t, tt.in))
		if got.Scheme+"://"+got.Host != tt.want {
			t.Errorf("upstreamHTTPOrigin(%q) = %q, want %q", tt.in, got.Scheme+"://"+got.Host, tt.want)
		}
	}
}
