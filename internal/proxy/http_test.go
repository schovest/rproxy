package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestHTTPProxy(t *testing.T) {
	// Create an upstream TLS server that returns a known response body
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("hello from upstream"))
	}))
	defer upstream.Close()

	// Create a local listener for the proxy
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Build a transport that trusts the upstream's self-signed certificate
	cert := upstream.Certificate()
	certPool := x509.NewCertPool()
	certPool.AddCert(cert)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:    certPool,
			MinVersion: tls.VersionTLS12,
		},
	}

	proxy := &HTTPProxy{
		Name:      "test-http",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream.URL,
		Transport: transport,
	}
	go proxy.Serve(ctx, local)

	// Client connects to proxy over plain HTTP
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hello from upstream" {
		t.Errorf("got body %q, want %q", string(body), "hello from upstream")
	}
}

func TestHTTPProxyHostHeader(t *testing.T) {
	// Upstream records the Host header it receives
	var receivedHost string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedHost = r.Host
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cert := upstream.Certificate()
	certPool := x509.NewCertPool()
	certPool.AddCert(cert)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:    certPool,
			MinVersion: tls.VersionTLS12,
		},
	}

	proxy := &HTTPProxy{
		Name:      "test-host-header",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream.URL,
		Transport: transport,
	}
	go proxy.Serve(ctx, local)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// The upstream should see its own host:port, not the proxy address
	upstreamURL, _ := url.Parse(upstream.URL)
	if receivedHost != upstreamURL.Host {
		t.Errorf("upstream received Host=%q, want %q", receivedHost, upstreamURL.Host)
	}
}

func TestHTTPProxyWithPathPrefix(t *testing.T) {
	// Upstream records the request path it receives
	var receivedPath string
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cert := upstream.Certificate()
	certPool := x509.NewCertPool()
	certPool.AddCert(cert)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:    certPool,
			MinVersion: tls.VersionTLS12,
		},
	}

	// Set upstream URL with a path prefix
	proxy := &HTTPProxy{
		Name:      "test-path-prefix",
		LocalAddr: local.Addr().String(),
		Upstream:  upstream.URL + "/api",
		Transport: transport,
	}
	go proxy.Serve(ctx, local)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + local.Addr().String() + "/users")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if receivedPath != "/api/users" {
		t.Errorf("upstream received path=%q, want %q", receivedPath, "/api/users")
	}
}
