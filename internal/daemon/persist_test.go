package daemon

import (
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rproxy/internal/config"
)

// A rule's plugin list is user configuration: saving the config must not drop
// it, or a restart silently disables the plugins.
func TestExportConfigKeepsPlugins(t *testing.T) {
	disabled := false
	cfg := &config.Config{Rules: []config.Rule{{
		Name:       "with-plugins",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:1",
		Protocol:   "tcp",
		Plugins:    []string{"ratelimit", "auth"},
		Enabled:    &disabled,
	}}}

	d := New(cfg)
	if err := d.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer d.Shutdown()

	out, err := d.ExportConfig()
	if err != nil {
		t.Fatalf("ExportConfig: %v", err)
	}
	if !strings.Contains(out, `plugins = ["ratelimit", "auth"]`) {
		t.Fatalf("exported config dropped the plugin list:\n%s", out)
	}

	parsed, err := config.ParseString(out)
	if err != nil {
		t.Fatalf("exported config does not parse: %v", err)
	}
	if len(parsed.Rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(parsed.Rules))
	}
	if got := strings.Join(parsed.Rules[0].Plugins, ","); got != "ratelimit,auth" {
		t.Fatalf("plugins after round-trip = %q, want %q", got, "ratelimit,auth")
	}
}

// Config saves can race (CLI add/remove, web UI, IPC). A shared temp path makes
// concurrent saves clobber each other and fail the rename; the writer must use a
// unique temp file and stay atomic.
func TestWriteFileAtomicUnderConcurrency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")

	const writers = 16
	payload := func(i int) []byte {
		return []byte(fmt.Sprintf("payload-%02d-%s", i, strings.Repeat("x", 4096)))
	}

	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- writeFileAtomic(path, payload(i), 0644)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent atomic write failed: %v", err)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(data) != len(payload(0)) || !strings.HasPrefix(string(data), "payload-") {
		t.Fatalf("file is a partial write: %d bytes: %q", len(data), string(data[:min(len(data), 40)]))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("temp files left behind: %v", names)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Changing the global upstream proxy must affect rules that already exist:
// otherwise the Settings page silently does nothing until a restart.
func TestSetProxyConfigRebuildsRuleDialers(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			c, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				io.Copy(c, c)
			}(c)
		}
	}()

	rule := config.Rule{
		Name:       "r1",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: upstream.Addr().String(),
		Protocol:   "tcp",
	}
	d := newTestDaemon(t, rule)
	addr := d.ListRules()[0].Listener.(net.Listener).Addr().String()

	echoOnce := func() error {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			return err
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := conn.Write([]byte("ping")); err != nil {
			return err
		}
		buf := make([]byte, 4)
		_, err = io.ReadFull(conn, buf)
		return err
	}

	if err := echoOnce(); err != nil {
		t.Fatalf("direct echo before proxy switch: %v", err)
	}

	// Point the global proxy at a dead SOCKS5 endpoint: after the switch every
	// new connection must fail in the dial phase.
	d.SetProxyConfig(config.ProxyConfig{Type: "socks5", Address: "127.0.0.1:1"})
	if err := echoOnce(); err == nil {
		t.Fatal("rule still bypassed the newly configured upstream proxy")
	}
}

// A failed import must leave the previous configuration serving, not wipe it.
func TestImportConfigRollsBackWhenRulesCannotStart(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			c, err := upstream.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				io.Copy(c, c)
			}(c)
		}
	}()

	rule := config.Rule{
		Name:       "keep",
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: upstream.Addr().String(),
		Protocol:   "tcp",
	}
	d := newTestDaemon(t, rule)

	squatter, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer squatter.Close()

	bad := fmt.Sprintf(`[server]
control_addr = "127.0.0.1:9527"
pid_file = "/tmp/rproxy-test.pid"

[[rules]]
name = "bad"
local_addr = %q
remote_addr = "127.0.0.1:1"
protocol = "tcp"
`, squatter.Addr().String())

	if err := d.ImportConfig(bad); err == nil {
		t.Fatal("ImportConfig should fail when a rule cannot bind its address")
	}

	rules := d.ListRules()
	if len(rules) != 1 || rules[0].Rule.Name != "keep" {
		t.Fatalf("failed import lost the previous rules: %+v", rules)
	}
	// Ephemeral test ports come back on a fresh port; a fixed local_addr from a
	// real config rebinds the same one.
	restoredAddr := rules[0].Listener.(net.Listener).Addr().String()

	conn, err := net.Dial("tcp", restoredAddr)
	if err != nil {
		t.Fatalf("previous rule no longer listening: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("write to restored rule: %v", err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("restored rule does not forward: %v", err)
	}
}

// Auth credentials live in the config file only. A save triggered by a rule
// change must keep them, otherwise the next restart silently disables
// authentication and the UI is open to the LAN.
func TestSaveConfigPreservesAuthCredentials(t *testing.T) {
	disabled := false
	cfg := &config.Config{
		Server: config.ServerConfig{
			ControlAddr:  "127.0.0.1:0",
			AuthUsername: "admin",
			AuthPassword: "s3cret",
		},
		Rules: []config.Rule{{
			Name:       "r",
			LocalAddr:  "127.0.0.1:0",
			RemoteAddr: "127.0.0.1:1",
			Protocol:   "tcp",
			Enabled:    &disabled,
		}},
	}

	d := New(cfg)
	d.configPath = filepath.Join(t.TempDir(), "config.toml")
	d.saveConfig()

	data, err := os.ReadFile(d.configPath)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	if !strings.Contains(string(data), `auth_username = "admin"`) || !strings.Contains(string(data), `auth_password = "s3cret"`) {
		t.Fatalf("saved config dropped the credentials:\n%s", data)
	}

	parsed, err := config.ParseString(string(data))
	if err != nil {
		t.Fatalf("saved config does not parse: %v", err)
	}
	if parsed.Server.AuthUsername != "admin" || parsed.Server.AuthPassword != "s3cret" {
		t.Fatalf("credentials after round-trip = %q/%q", parsed.Server.AuthUsername, parsed.Server.AuthPassword)
	}

	// The export shown to users (and shipped through the API) must not leak the
	// password.
	out, err := d.ExportConfig()
	if err != nil {
		t.Fatalf("ExportConfig: %v", err)
	}
	if strings.Contains(out, "s3cret") {
		t.Fatalf("ExportConfig leaked the password:\n%s", out)
	}
}
