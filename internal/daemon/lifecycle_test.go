package daemon

import (
	"net"
	"sync"
	"testing"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/proxy"
)

// blockingProxy stands in for a protocol proxy whose Close takes a while
// (draining live connections). It records that Close was entered and waits for
// the test to release it.
type blockingProxy struct {
	started     chan struct{}
	release     chan struct{}
	once        sync.Once
	releaseOnce sync.Once
}

func newBlockingProxy() *blockingProxy {
	return &blockingProxy{started: make(chan struct{}), release: make(chan struct{})}
}

func (b *blockingProxy) Close() error {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return nil
}

func (b *blockingProxy) releaseNow() {
	b.releaseOnce.Do(func() { close(b.release) })
}

func (b *blockingProxy) ConnCount() int64                { return 0 }
func (b *blockingProxy) Stats() proxy.ProxyStatsSnapshot { return proxy.ProxyStatsSnapshot{} }

func newTestDaemon(t *testing.T, rules ...config.Rule) *Daemon {
	t.Helper()
	cfg := &config.Config{}
	d := New(cfg)
	for _, r := range rules {
		if err := d.AddRule(r); err != nil {
			t.Fatalf("AddRule(%s): %v", r.Name, err)
		}
	}
	t.Cleanup(d.Shutdown)
	return d
}

func tcpRule(name string) config.Rule {
	return config.Rule{
		Name:       name,
		LocalAddr:  "127.0.0.1:0",
		RemoteAddr: "127.0.0.1:1",
		Protocol:   "tcp",
	}
}

// A rule mutation must never hold rulesMu while closing the proxy: Close can
// take as long as the slowest live connection, and every listing/stats call
// needs the lock. The daemon must stay responsive while a rule drains.
func TestRuleMutationDoesNotHoldLockWhileClosing(t *testing.T) {
	cases := []struct {
		name string
		run  func(*Daemon) error
	}{
		{"RemoveRule", func(d *Daemon) error { return d.RemoveRule("r1") }},
		{"PauseRule", func(d *Daemon) error { return d.PauseRule("r1") }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDaemon(t, tcpRule("r1"))
			bp := newBlockingProxy()
			t.Cleanup(bp.releaseNow)
			d.rulesMu.Lock()
			d.rules["r1"].Proxy = bp
			d.rulesMu.Unlock()

			done := make(chan error, 1)
			go func() { done <- tc.run(d) }()

			select {
			case <-bp.started:
			case <-time.After(2 * time.Second):
				t.Fatal("proxy Close was never called")
			}

			// While Close is in flight, reads of the rules table must not block.
			listDone := make(chan struct{})
			go func() {
				d.ListRules()
				d.GetStats()
				close(listDone)
			}()
			select {
			case <-listDone:
			case <-time.After(2 * time.Second):
				t.Fatal("ListRules/GetStats blocked while a rule was closing (rulesMu held during Close)")
			}

			bp.releaseNow()
			if err := <-done; err != nil {
				t.Fatalf("%s returned error: %v", tc.name, err)
			}
		})
	}
}

// A failed update must not silently delete the rule: the old configuration has
// to be restored and keep serving.
func TestUpdateRuleKeepsOriginalRuleWhenNewConfigFails(t *testing.T) {
	squatter, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer squatter.Close()
	taken := squatter.Addr().String() // guaranteed to fail to bind

	d := newTestDaemon(t, tcpRule("a"))

	bad := tcpRule("a")
	bad.LocalAddr = taken

	if err := d.UpdateRule("a", bad); err == nil {
		t.Fatal("UpdateRule with an unbindable address should fail")
	}

	rules := d.ListRules()
	if len(rules) != 1 || rules[0].Rule.Name != "a" {
		t.Fatalf("failed update dropped the rule; got %d rules: %+v", len(rules), rules)
	}
	if rules[0].Rule.LocalAddr == taken {
		t.Fatalf("failed update left the broken address in place: %s", taken)
	}
	if rules[0].Proxy == nil {
		t.Fatal("restored rule has no proxy")
	}
}

// ResumeRule on a rule that failed to start must keep the paused entry rather
// than making the rule disappear from listings.
func TestResumeRuleKeepsRuleWhenStartFails(t *testing.T) {
	squatter, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer squatter.Close()

	d := newTestDaemon(t, tcpRule("b"))
	if err := d.PauseRule("b"); err != nil {
		t.Fatalf("PauseRule: %v", err)
	}

	d.rulesMu.Lock()
	d.rules["b"].Rule.LocalAddr = squatter.Addr().String()
	d.rulesMu.Unlock()

	if err := d.ResumeRule("b"); err == nil {
		t.Fatal("ResumeRule on an unbindable address should fail")
	}

	rules := d.ListRules()
	if len(rules) != 1 || rules[0].Rule.Name != "b" {
		t.Fatalf("failed resume dropped the rule; got %d rules: %+v", len(rules), rules)
	}
	if rules[0].Rule.IsEnabled() {
		t.Fatal("failed resume left the rule marked enabled")
	}
}
