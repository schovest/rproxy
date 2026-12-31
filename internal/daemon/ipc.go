package daemon

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"rproxy/internal/config"
	"rproxy/internal/logger"
	"rproxy/internal/proxy"
)

type IPCMessage struct {
	Type       string `json:"type"`
	Name       string `json:"name,omitempty"`
	LocalAddr  string `json:"local_addr,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Protocol   string `json:"protocol,omitempty"`
	NewName    string `json:"new_name,omitempty"`
	Proxy      string `json:"proxy,omitempty"`

	RewriteReferer   *bool `json:"rewrite_referer,omitempty"`
	RewriteOrigin    *bool `json:"rewrite_origin,omitempty"`
	RewriteLocation  *bool `json:"rewrite_location,omitempty"`
	RewriteCookie    *bool `json:"rewrite_cookie,omitempty"`
	ForwardWSHeaders *bool `json:"forward_ws_headers,omitempty"`
}

type IPCResponse struct {
	Type    string      `json:"type"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type IPCClient struct {
	addr string
}

func NewIPCClient(addr string) *IPCClient {
	return &IPCClient{addr: addr}
}

func (c *IPCClient) Send(msg IPCMessage) (*IPCResponse, error) {
	conn, err := net.Dial("tcp", c.addr)
	if err != nil {
		return nil, fmt.Errorf("connect to daemon at %s: %w", c.addr, err)
	}
	defer conn.Close()

	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	data = append(data, '\n')

	if _, err := conn.Write(data); err != nil {
		return nil, fmt.Errorf("write: %w", err)
	}

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return nil, fmt.Errorf("no response from daemon")
	}
	var resp IPCResponse
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	return &resp, nil
}

func (c *IPCClient) Ping() error {
	resp, err := c.Send(IPCMessage{Type: "ping"})
	if err != nil {
		return err
	}
	if resp.Type != "ok" {
		return fmt.Errorf("ping failed: %s", resp.Message)
	}
	return nil
}

func (c *IPCClient) AddRule(rule config.Rule) error {
	resp, err := c.Send(IPCMessage{
		Type:             "add",
		Name:             rule.Name,
		LocalAddr:        rule.LocalAddr,
		RemoteAddr:       rule.RemoteAddr,
		Upstream:         rule.Upstream,
		Protocol:         rule.Protocol,
		Proxy:            rule.Proxy,
		RewriteReferer:   rule.RewriteReferer,
		RewriteOrigin:    rule.RewriteOrigin,
		RewriteLocation:  rule.RewriteLocation,
		RewriteCookie:    rule.RewriteCookie,
		ForwardWSHeaders: rule.ForwardWSHeaders,
	})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) UpdateRule(originalName string, rule config.Rule) error {
	resp, err := c.Send(IPCMessage{
		Type:             "update",
		Name:             originalName,
		NewName:          rule.Name,
		LocalAddr:        rule.LocalAddr,
		RemoteAddr:       rule.RemoteAddr,
		Upstream:         rule.Upstream,
		Protocol:         rule.Protocol,
		Proxy:            rule.Proxy,
		RewriteReferer:   rule.RewriteReferer,
		RewriteOrigin:    rule.RewriteOrigin,
		RewriteLocation:  rule.RewriteLocation,
		RewriteCookie:    rule.RewriteCookie,
		ForwardWSHeaders: rule.ForwardWSHeaders,
	})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) RemoveRule(name string) error {
	resp, err := c.Send(IPCMessage{Type: "remove", Name: name})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) ListRules() ([]RuleDTO, error) {
	resp, err := c.Send(IPCMessage{Type: "list"})
	if err != nil {
		return nil, err
	}
	if resp.Type == "error" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	data, _ := json.Marshal(resp.Data)
	var rules []RuleDTO
	json.Unmarshal(data, &rules)
	return rules, nil
}

type StatusData struct {
	Uptime      string    `json:"uptime"`
	RuleCount   int       `json:"rule_count"`
	Connections int64     `json:"connections"`
	Rules       []RuleDTO `json:"rules"`
}

func (c *IPCClient) Status() (*StatusData, error) {
	resp, err := c.Send(IPCMessage{Type: "status"})
	if err != nil {
		return nil, err
	}
	if resp.Type == "error" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	data, _ := json.Marshal(resp.Data)
	var status StatusData
	json.Unmarshal(data, &status)
	return &status, nil
}

func (c *IPCClient) PauseRule(name string) error {
	resp, err := c.Send(IPCMessage{Type: "pause", Name: name})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) ResumeRule(name string) error {
	resp, err := c.Send(IPCMessage{Type: "resume", Name: name})
	if err != nil {
		return err
	}
	if resp.Type == "error" {
		return fmt.Errorf("%s", resp.Message)
	}
	return nil
}

func (c *IPCClient) GetStats() (map[string]proxy.ProxyStatsSnapshot, error) {
	resp, err := c.Send(IPCMessage{Type: "stats"})
	if err != nil {
		return nil, err
	}
	if resp.Type == "error" {
		return nil, fmt.Errorf("%s", resp.Message)
	}
	data, _ := json.Marshal(resp.Data)
	var stats map[string]proxy.ProxyStatsSnapshot
	json.Unmarshal(data, &stats)
	return stats, nil
}

const (
	defaultIPCReadTimeout = 30 * time.Second
	defaultIPCMaxConns    = 64
)

type IPCServer struct {
	daemon  *Daemon
	ln      net.Listener
	started time.Time

	mu    sync.Mutex
	conns map[net.Conn]struct{}
	shut  bool

	// readTimeout bounds how long a client may stall before its connection is
	// dropped; maxConns bounds concurrent clients. Both are fields so tests can
	// lower them.
	readTimeout time.Duration
	maxConns    int
}

func NewIPCServer(d *Daemon) *IPCServer {
	return &IPCServer{
		daemon:      d,
		started:     time.Now(),
		conns:       make(map[net.Conn]struct{}),
		readTimeout: defaultIPCReadTimeout,
		maxConns:    defaultIPCMaxConns,
	}
}

func (s *IPCServer) Listen(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("ipc listen %s: %w", addr, err)
	}
	s.ln = ln
	logger.SysInfof("IPC server listening on %s", addr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				if s.isShut() {
					return
				}
				select {
				case <-s.daemon.ctx.Done():
					return
				default:
					logger.SysWarnf("ipc accept: %v", err)
					continue
				}
			}
			if !s.track(conn) {
				conn.Close()
				return
			}
			go s.handleConn(conn)
		}
	}()
	return nil
}

// isShut reports whether Close has been called.
func (s *IPCServer) isShut() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shut
}

// track registers conn for shutdown and enforcement of maxConns. It returns
// false when the server is shutting down or already at capacity.
func (s *IPCServer) track(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shut {
		return false
	}
	if len(s.conns) >= s.maxConns {
		conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		conn.Write([]byte(`{"type":"error","message":"server busy"}` + "\n"))
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *IPCServer) Addr() string {
	if s.ln != nil {
		return s.ln.Addr().String()
	}
	return ""
}

func (s *IPCServer) Close() error {
	s.mu.Lock()
	if s.shut {
		s.mu.Unlock()
		return nil
	}
	s.shut = true
	conns := make([]net.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()

	var firstErr error
	if s.ln != nil {
		firstErr = s.ln.Close()
	}
	for _, conn := range conns {
		conn.Close()
	}
	return firstErr
}

func (s *IPCServer) handleConn(conn net.Conn) {
	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		conn.Close()
	}()
	if s.readTimeout > 0 {
		conn.SetDeadline(time.Now().Add(s.readTimeout))
	}

	scanner := bufio.NewScanner(conn)
	if !scanner.Scan() {
		return
	}

	var msg IPCMessage
	if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
		s.writeResponse(conn, IPCResponse{Type: "error", Message: "invalid json"})
		return
	}

	switch msg.Type {
	case "ping":
		s.writeResponse(conn, IPCResponse{Type: "ok", Message: "pong"})

	case "add":
		rule := config.Rule{
			Name:       msg.Name,
			LocalAddr:  msg.LocalAddr,
			RemoteAddr: msg.RemoteAddr,
			Protocol:   msg.Protocol,
			Proxy:      msg.Proxy,
			Upstream:   msg.Upstream,

			RewriteReferer:   msg.RewriteReferer,
			RewriteOrigin:    msg.RewriteOrigin,
			RewriteLocation:  msg.RewriteLocation,
			RewriteCookie:    msg.RewriteCookie,
			ForwardWSHeaders: msg.ForwardWSHeaders,
		}
		if err := s.daemon.AddRule(rule); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule added"})
		}

	case "remove":
		if msg.Name == "" {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: "name is required"})
			return
		}
		if err := s.daemon.RemoveRule(msg.Name); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule removed"})
		}

	case "list":
		rules := s.daemon.ListRuleDTOs()
		s.writeResponse(conn, IPCResponse{Type: "ok", Data: rules})

	case "status":
		rules := s.daemon.ListRuleDTOs()
		var totalConn int64
		for _, r := range rules {
			totalConn += r.ConnCount
		}
		s.writeResponse(conn, IPCResponse{
			Type: "ok",
			Data: StatusData{
				Uptime:      time.Since(s.started).String(),
				RuleCount:   len(rules),
				Connections: totalConn,
				Rules:       rules,
			},
		})

	case "pause":
		if msg.Name == "" {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: "name is required"})
			return
		}
		if err := s.daemon.PauseRule(msg.Name); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule paused"})
		}

	case "resume":
		if msg.Name == "" {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: "name is required"})
			return
		}
		if err := s.daemon.ResumeRule(msg.Name); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule resumed"})
		}

	case "stats":
		stats := s.daemon.GetStats()
		s.writeResponse(conn, IPCResponse{Type: "ok", Data: stats})

	case "update":
		if msg.Name == "" {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: "original name is required"})
			return
		}
		newName := msg.NewName
		if newName == "" {
			newName = msg.Name
		}
		rule := config.Rule{
			Name:       newName,
			LocalAddr:  msg.LocalAddr,
			RemoteAddr: msg.RemoteAddr,
			Protocol:   msg.Protocol,
			Proxy:      msg.Proxy,
			Upstream:   msg.Upstream,

			RewriteReferer:   msg.RewriteReferer,
			RewriteOrigin:    msg.RewriteOrigin,
			RewriteLocation:  msg.RewriteLocation,
			RewriteCookie:    msg.RewriteCookie,
			ForwardWSHeaders: msg.ForwardWSHeaders,
		}
		if err := s.daemon.UpdateRule(msg.Name, rule); err != nil {
			s.writeResponse(conn, IPCResponse{Type: "error", Message: err.Error()})
		} else {
			s.writeResponse(conn, IPCResponse{Type: "ok", Message: "rule updated"})
		}

	default:
		s.writeResponse(conn, IPCResponse{Type: "error", Message: fmt.Sprintf("unknown command: %s", msg.Type)})
	}
}

func (s *IPCServer) writeResponse(conn net.Conn, resp IPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	data = append(data, '\n')
	conn.Write(data)
}
