package ui

import (
	"encoding/json"
	"log"
	"net/http"

	"rproxy/internal/logger"

	"nhooyr.io/websocket"
)

type WebServer struct {
	ruleSvc  *RuleService
	statsSvc *StatsService
	logSvc   *LogService
	sysSvc   *SystemService
	app      *App
}

func NewWebServer(ruleSvc *RuleService, statsSvc *StatsService, logSvc *LogService, sysSvc *SystemService, app *App) *WebServer {
	return &WebServer{ruleSvc: ruleSvc, statsSvc: statsSvc, logSvc: logSvc, sysSvc: sysSvc, app: app}
}

func (ws *WebServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/rules/list", ws.handleRulesList)
	mux.HandleFunc("/api/rules/add", ws.handleRulesAdd)
	mux.HandleFunc("/api/rules/remove", ws.handleRulesRemove)
	mux.HandleFunc("/api/rules/pause", ws.handleRulesPause)
	mux.HandleFunc("/api/rules/resume", ws.handleRulesResume)
	mux.HandleFunc("/api/stats/get", ws.handleStatsGet)
	mux.HandleFunc("/api/logs/get", ws.handleLogsGet)
	mux.HandleFunc("/api/system/status", ws.handleSystemStatus)
	mux.HandleFunc("/api/system/export-config", ws.handleExportConfig)
	mux.HandleFunc("/api/system/import-config", ws.handleImportConfig)
	mux.HandleFunc("/ws", ws.handleWebSocket)
	return mux
}

func (ws *WebServer) handleRulesList(w http.ResponseWriter, r *http.Request) {
	rules := ws.ruleSvc.ListRules()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": rules})
}

func (ws *WebServer) handleRulesAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		LocalAddr  string `json:"localAddr"`
		RemoteAddr string `json:"remoteAddr"`
		Upstream   string `json:"upstream"`
		Protocol   string `json:"protocol"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.ruleSvc.AddRule(req.Name, req.LocalAddr, req.RemoteAddr, req.Upstream, req.Protocol); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

func (ws *WebServer) handleRulesRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.ruleSvc.RemoveRule(req.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

func (ws *WebServer) handleRulesPause(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.ruleSvc.PauseRule(req.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

func (ws *WebServer) handleRulesResume(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.ruleSvc.ResumeRule(req.Name); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

func (ws *WebServer) handleStatsGet(w http.ResponseWriter, r *http.Request) {
	stats := ws.statsSvc.GetStats()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": stats})
}

func (ws *WebServer) handleLogsGet(w http.ResponseWriter, r *http.Request) {
	logs := ws.logSvc.GetLogs()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": logs})
}

func (ws *WebServer) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	status := ws.sysSvc.GetStatus()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": status})
}

func (ws *WebServer) handleExportConfig(w http.ResponseWriter, r *http.Request) {
	config, err := ws.sysSvc.ExportConfig()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": config})
}

func (ws *WebServer) handleImportConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := ws.sysSvc.ImportConfig(req.Content); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"result": "ok"})
}

func (ws *WebServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Printf("ws accept: %v", err)
		return
	}
	defer conn.CloseNow()

	// Subscribe to log events
	logCh := logger.Subscribe()
	defer logger.Unsubscribe(logCh)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case entry, ok := <-logCh:
			if !ok {
				return
			}
			data, _ := json.Marshal(map[string]interface{}{
				"event": EventLogEntry,
				"data":  entry,
			})
			err := conn.Write(ctx, websocket.MessageText, data)
			if err != nil {
				return
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
