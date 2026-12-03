package ui

import (
	"rproxy/internal/config"
	"rproxy/internal/daemon"
	"rproxy/internal/logger"
)

type RuleService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewRuleService(d *daemon.Daemon, app *App) *RuleService {
	return &RuleService{daemon: d, app: app}
}

func boolPtr(v bool) *bool { return &v }

func (s *RuleService) ListRules() []daemon.RuleDTO {
	return s.daemon.ListRuleDTOs()
}

func (s *RuleService) AddRule(name, localAddr, remoteAddr, upstream, protocol, proxy string, rewriteReferer, rewriteOrigin, rewriteLocation, rewriteCookie, forwardWSHeaders bool) error {
	rule := config.Rule{
		Name:       name,
		LocalAddr:  localAddr,
		RemoteAddr: remoteAddr,
		Upstream:   upstream,
		Protocol:   protocol,
		Proxy:      proxy,

		RewriteReferer:   boolPtr(rewriteReferer),
		RewriteOrigin:    boolPtr(rewriteOrigin),
		RewriteLocation:  boolPtr(rewriteLocation),
		RewriteCookie:    boolPtr(rewriteCookie),
		ForwardWSHeaders: boolPtr(forwardWSHeaders),
	}
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := s.daemon.AddRule(rule); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}

func (s *RuleService) UpdateRule(originalName, name, localAddr, remoteAddr, upstream, protocol, proxy string, rewriteReferer, rewriteOrigin, rewriteLocation, rewriteCookie, forwardWSHeaders bool) error {
	rule := config.Rule{
		Name:       name,
		LocalAddr:  localAddr,
		RemoteAddr: remoteAddr,
		Upstream:   upstream,
		Protocol:   protocol,
		Proxy:      proxy,

		RewriteReferer:   boolPtr(rewriteReferer),
		RewriteOrigin:    boolPtr(rewriteOrigin),
		RewriteLocation:  boolPtr(rewriteLocation),
		RewriteCookie:    boolPtr(rewriteCookie),
		ForwardWSHeaders: boolPtr(forwardWSHeaders),
	}
	if err := rule.Validate(); err != nil {
		return err
	}
	if err := s.daemon.UpdateRule(originalName, rule); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}

func (s *RuleService) RemoveRule(name string) error {
	if err := s.daemon.RemoveRule(name); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}

func (s *RuleService) PauseRule(name string) error {
	if err := s.daemon.PauseRule(name); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}

func (s *RuleService) ResumeRule(name string) error {
	if err := s.daemon.ResumeRule(name); err != nil {
		return err
	}
	s.app.EmitEvent(EventRulesChanged, nil)
	return nil
}

type StatsService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewStatsService(d *daemon.Daemon, app *App) *StatsService {
	return &StatsService{daemon: d, app: app}
}

type StatsSnapshot struct {
	Rules      []RuleStats `json:"rules"`
	TotalConns int64       `json:"total_conns"`
	BytesIn    int64       `json:"bytes_in"`
	BytesOut   int64       `json:"bytes_out"`
}

type RuleStats struct {
	Name      string `json:"name"`
	ConnCount int64  `json:"conn_count"`
	BytesIn   int64  `json:"bytes_in"`
	BytesOut  int64  `json:"bytes_out"`
	ConnTotal int64  `json:"conn_total"`
}

func (s *StatsService) GetStats() StatsSnapshot {
	allStats := s.daemon.GetStats()
	dtos := s.daemon.ListRuleDTOs()

	snap := StatsSnapshot{}
	ruleStats := make([]RuleStats, 0, len(allStats))
	for _, dto := range dtos {
		st := allStats[dto.Name]
		rs := RuleStats{
			Name:      dto.Name,
			ConnCount: st.ConnCount,
			BytesIn:   st.BytesIn,
			BytesOut:  st.BytesOut,
			ConnTotal: st.ConnTotal,
		}
		ruleStats = append(ruleStats, rs)
		snap.TotalConns += st.ConnCount
		snap.BytesIn += st.BytesIn
		snap.BytesOut += st.BytesOut
	}
	snap.Rules = ruleStats
	return snap
}

type LogService struct {
	app *App
}

func NewLogService(app *App) *LogService {
	return &LogService{app: app}
}

func (s *LogService) GetLogs() []logger.LogEntry {
	return logger.Entries()
}

type SystemService struct {
	daemon *daemon.Daemon
	app    *App
}

func NewSystemService(d *daemon.Daemon, app *App) *SystemService {
	return &SystemService{daemon: d, app: app}
}

func (s *SystemService) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"uptime":    s.daemon.Uptime().String(),
		"ruleCount": len(s.daemon.ListRules()),
		"version":   s.app.Version(),
	}
}

func (s *SystemService) Shutdown() {
	s.daemon.Shutdown()
}

func (s *SystemService) ExportConfig() (string, error) {
	return s.daemon.ExportConfig()
}

func (s *SystemService) ImportConfig(tomlContent string) error {
	return s.daemon.ImportConfig(tomlContent)
}

type ProxyConfigDTO struct {
	Type     string `json:"type"`
	Address  string `json:"address"`
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *SystemService) GetProxyConfig() ProxyConfigDTO {
	cfg := s.daemon.Cfg().Proxy
	return ProxyConfigDTO{
		Type:     cfg.Type,
		Address:  cfg.Address,
		Username: cfg.Username,
		Password: cfg.Password,
	}
}

func (s *SystemService) SetProxyConfig(dto ProxyConfigDTO) error {
	s.daemon.SetProxyConfig(config.ProxyConfig{
		Type:     dto.Type,
		Address:  dto.Address,
		Username: dto.Username,
		Password: dto.Password,
	})
	return nil
}

func (s *App) Cfg() *config.Config { return s.cfg }
