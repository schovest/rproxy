package proxy

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// RewriteConfig controls transparent reverse-proxy header rewriting. All
// options are per-rule and default to enabled in the daemon.
type RewriteConfig struct {
	Referer   bool
	Origin    bool
	Location  bool
	Cookie    bool
	WSHeaders bool
}

type publicOriginKey struct{}

// requestOrigin returns the origin the visitor used to reach the proxy.
func requestOrigin(r *http.Request) *url.URL {
	if r == nil {
		return nil
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return &url.URL{Scheme: scheme, Host: r.Host}
}

func publicOriginFromContext(r *http.Request) *url.URL {
	if r == nil {
		return nil
	}
	if u, ok := r.Context().Value(publicOriginKey{}).(*url.URL); ok {
		return u
	}
	return nil
}

func withPublicOrigin(r *http.Request, origin *url.URL) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), publicOriginKey{}, origin))
}

// upstreamHTTPOrigin maps a WebSocket upstream scheme to the corresponding
// HTTP origin scheme (ws→http, wss→https). Referer/Origin are HTTP origins.
func upstreamHTTPOrigin(u *url.URL) *url.URL {
	if u == nil {
		return nil
	}
	out := *u
	switch strings.ToLower(out.Scheme) {
	case "ws":
		out.Scheme = "http"
	case "wss":
		out.Scheme = "https"
	}
	return &out
}

func portOrDefault(port, scheme string) string {
	if port != "" {
		return port
	}
	switch strings.ToLower(scheme) {
	case "http", "ws":
		return "80"
	case "https", "wss":
		return "443"
	default:
		return ""
	}
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return portOrDefault(a.Port(), a.Scheme) == portOrDefault(b.Port(), b.Scheme)
}

// sameUpstreamAuthority matches a Location value against the configured
// upstream. A protocol-relative Location (empty scheme) inherits the upstream
// scheme for default-port comparison.
func sameUpstreamAuthority(loc, upstream *url.URL) bool {
	if loc == nil || upstream == nil {
		return false
	}
	if !strings.EqualFold(loc.Hostname(), upstream.Hostname()) {
		return false
	}
	locScheme := loc.Scheme
	if locScheme == "" {
		locScheme = upstream.Scheme
	}
	return portOrDefault(loc.Port(), locScheme) == portOrDefault(upstream.Port(), upstream.Scheme)
}

func rewriteRefererValue(value string, public, upstream *url.URL) string {
	if value == "" || public == nil || public.Host == "" || upstream == nil {
		return value
	}
	ref, err := url.Parse(value)
	if err != nil || ref.Scheme == "" || ref.Host == "" {
		return value
	}
	if !sameOrigin(ref, public) {
		return value
	}
	ref.Scheme = upstream.Scheme
	ref.Host = upstream.Host
	ref.User = nil
	return ref.String()
}

func rewriteOriginValue(value string, public, upstream *url.URL) string {
	if value == "" || strings.EqualFold(strings.TrimSpace(value), "null") ||
		public == nil || public.Host == "" || upstream == nil {
		return value
	}
	origin, err := url.Parse(value)
	if err != nil || origin.Scheme == "" || origin.Host == "" {
		return value
	}
	if !sameOrigin(origin, public) {
		return value
	}
	return upstream.Scheme + "://" + upstream.Host
}

func rewriteLocationValue(value string, upstream, public *url.URL) string {
	if value == "" || public == nil || public.Host == "" || upstream == nil {
		return value
	}
	loc, err := url.Parse(value)
	if err != nil || loc.Host == "" {
		return value
	}
	if !sameUpstreamAuthority(loc, upstream) {
		return value
	}
	loc.Scheme = public.Scheme
	loc.Host = public.Host
	loc.User = nil
	return loc.String()
}

func rewriteCookieDomain(publicHost, oldDomain string) string {
	host := strings.ToLower(strings.TrimSpace(publicHost))
	oldDomain = strings.TrimSpace(oldDomain)
	if host == "" || oldDomain == "" || net.ParseIP(host) != nil {
		return ""
	}
	// Single-label hosts such as localhost cannot safely carry a Domain
	// attribute; a host-only cookie is what the browser will accept.
	if !strings.Contains(host, ".") {
		return ""
	}
	if strings.HasPrefix(oldDomain, ".") {
		return "." + host
	}
	return host
}

func rewriteSetCookieValue(value string, public *url.URL) string {
	if value == "" || public == nil || public.Host == "" {
		return value
	}
	secure := strings.EqualFold(public.Scheme, "https")
	parts := strings.Split(value, ";")
	out := make([]string, 0, len(parts))
	for i, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if i == 0 {
			out = append(out, trimmed)
			continue
		}
		name, attrValue, hasValue := strings.Cut(trimmed, "=")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "domain":
			if !hasValue {
				continue
			}
			if domain := rewriteCookieDomain(public.Hostname(), attrValue); domain != "" {
				out = append(out, "Domain="+domain)
			}
		case "secure":
			if secure {
				out = append(out, "Secure")
			}
		default:
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return value
	}
	return strings.Join(out, "; ")
}

func rewriteHeaderValues(h http.Header, key string, fn func(string) string) {
	values, ok := h[key]
	if !ok {
		return
	}
	for i, value := range values {
		values[i] = fn(value)
	}
}

func rewriteLocationHeaders(h http.Header, upstream, public *url.URL) {
	values := h.Values("Location")
	if len(values) == 0 {
		return
	}
	rewritten := make([]string, len(values))
	for i, value := range values {
		rewritten[i] = rewriteLocationValue(value, upstream, public)
	}
	h["Location"] = rewritten
}

func rewriteSetCookieHeaders(h http.Header, public *url.URL) {
	values := h.Values("Set-Cookie")
	if len(values) == 0 {
		return
	}
	rewritten := make([]string, len(values))
	for i, value := range values {
		rewritten[i] = rewriteSetCookieValue(value, public)
	}
	h["Set-Cookie"] = rewritten
}

var forwardingHeaders = []string{
	"Forwarded",
	"X-Forwarded-For",
	"X-Forwarded-Host",
	"X-Forwarded-Proto",
}

// copyForwardingHeaders restores the forwarding headers that the
// httputil.ReverseProxy Rewrite path removes before invoking Rewrite. They are
// copied verbatim: rproxy never appends the client IP.
func copyForwardingHeaders(dst, src http.Header) {
	for _, name := range forwardingHeaders {
		if values, ok := src[name]; ok {
			dst[name] = append([]string(nil), values...)
			continue
		}
		delete(dst, name)
	}
}
