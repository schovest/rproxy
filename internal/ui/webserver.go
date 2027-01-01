package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"rproxy/internal/logger"

	"nhooyr.io/websocket"
)

// WebServer provides the HTTP API for web-only and hybrid modes.
//
// All API endpoints follow the callBinding convention, matching the frontend's
// import('../bindings/rproxy/{Service}.js').{Method}(...args) pattern:
//
//	POST /api/{Service}/{Method}
//	Body: JSON array of positional arguments
//	Response: {"result": <value>} on success, {"error": "<message>"} on failure
//
// Endpoints:
//
//	RuleService:
//	  ListRules   POST /api/RuleService/ListRules     body: []               → result: RuleDTO[]
//	  AddRule     POST /api/RuleService/AddRule       body: [name, local, remote, upstream, protocol, proxy, rewriteReferer, rewriteOrigin, rewriteLocation, rewriteCookie, forwardWSHeaders]
//	  RemoveRule  POST /api/RuleService/RemoveRule    body: [name]
//	  PauseRule   POST /api/RuleService/PauseRule     body: [name]
//	  ResumeRule  POST /api/RuleService/ResumeRule    body: [name]
//	  UpdateRule  POST /api/RuleService/UpdateRule    body: [originalName, name, localAddr, remoteAddr, upstream, protocol, proxy, rewriteReferer, rewriteOrigin, rewriteLocation, rewriteCookie, forwardWSHeaders]
//
//	StatsService:
//	  GetStats    POST /api/StatsService/GetStats      body: []               → result: StatsSnapshot
//
//	LogService:
//	  GetLogs     POST /api/LogService/GetLogs         body: []               → result: LogEntry[]
//
//	SystemService:
//	  GetStatus      POST /api/SystemService/GetStatus      body: []         → result: {uptime, ruleCount, version}
//	  Shutdown       POST /api/SystemService/Shutdown       body: []
//	  ExportConfig   POST /api/SystemService/ExportConfig   body: []         → result: string (TOML)
//	  ImportConfig   POST /api/SystemService/ImportConfig   body: [tomlContent]
//
// WebSocket:
//
//	GET /ws → JSON messages: {"event":"log:entry","data":LogEntry}
type WebServer struct {
	ruleSvc  *RuleService
	statsSvc *StatsService
	logSvc   *LogService
	sysSvc   *SystemService
	app      *App
	hub      *EventHub
	auth     *Authenticator
}

const (
	loginPath      = "/api/SystemService/Login"
	authStatusPath = "/api/SystemService/AuthStatus"
)

// SetAuth installs the authenticator. A nil or disabled authenticator serves
// every client without a token.
func (ws *WebServer) SetAuth(auth *Authenticator) { ws.auth = auth }

func NewWebServer(ruleSvc *RuleService, statsSvc *StatsService, logSvc *LogService, sysSvc *SystemService, app *App) *WebServer {
	return &WebServer{ruleSvc: ruleSvc, statsSvc: statsSvc, logSvc: logSvc, sysSvc: sysSvc, app: app, hub: NewEventHub()}
}

func (ws *WebServer) Handler() http.Handler {
	mux := http.NewServeMux()

	// RuleService
	mux.HandleFunc("/api/RuleService/ListRules", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/RuleService/AddRule", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/RuleService/RemoveRule", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/RuleService/PauseRule", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/RuleService/ResumeRule", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/RuleService/UpdateRule", ws.wrapToPOST(ws.handleCallBinding))

	// StatsService
	mux.HandleFunc("/api/StatsService/GetStats", ws.wrapToPOST(ws.handleCallBinding))

	// LogService
	mux.HandleFunc("/api/LogService/GetLogs", ws.wrapToPOST(ws.handleCallBinding))

	// SystemService
	mux.HandleFunc("/api/SystemService/GetStatus", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/SystemService/Shutdown", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/SystemService/ExportConfig", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/SystemService/ImportConfig", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/SystemService/GetProxyConfig", ws.wrapToPOST(ws.handleCallBinding))
	mux.HandleFunc("/api/SystemService/SetProxyConfig", ws.wrapToPOST(ws.handleCallBinding))

	// Authentication (open to every client, guarded elsewhere)
	mux.HandleFunc(loginPath, ws.wrapToPOST(ws.handleLogin))
	mux.HandleFunc(authStatusPath, ws.wrapToPOST(ws.handleAuthStatus))

	// WebSocket
	mux.HandleFunc("/ws", ws.handleWebSocket)

	return ws.guardAuth(mux)
}

// guardAuth enforces token authentication for clients that are not on loopback.
// Login and AuthStatus stay open so a browser can obtain a token, and the
// WebSocket accepts ?token= because browsers cannot set request headers on
// WebSocket handshakes.
func (ws *WebServer) guardAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath || r.URL.Path == authStatusPath {
			next.ServeHTTP(w, r)
			return
		}
		if !ws.auth.Required(r.RemoteAddr) {
			next.ServeHTTP(w, r)
			return
		}
		if err := ws.auth.Verify(tokenFromRequest(r)); err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="rproxy"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// tokenFromRequest accepts the Authorization header or the token query
// parameter (the only option WebSocket clients have).
func tokenFromRequest(r *http.Request) string {
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, tokenHeaderPrefix) {
		return strings.TrimSpace(strings.TrimPrefix(header, tokenHeaderPrefix))
	}
	return r.URL.Query().Get(tokenQueryParameter)
}

type loginResult struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
	Username  string `json:"username"`
}

type authStatusResult struct {
	Required      bool   `json:"required"`
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username"`
}

func (ws *WebServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	var args []interface{}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&args)
	}
	token, expires, err := ws.auth.Login(r.RemoteAddr, strArg(args, 0), strArg(args, 1))
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, ErrTooManyFailures) {
			status = http.StatusTooManyRequests
			w.Header().Set("Retry-After", strconv.Itoa(int(loginFailureWindow.Seconds())))
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": loginResult{
		Token:     token,
		ExpiresAt: expires.Unix(),
		Username:  strArg(args, 0),
	}})
}

func (ws *WebServer) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	required := ws.auth.Required(r.RemoteAddr)
	authenticated := true
	if required {
		authenticated = ws.auth.Verify(tokenFromRequest(r)) == nil
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": authStatusResult{
		Required:      required,
		Authenticated: authenticated,
		Username:      ws.auth.Username(),
	}})
}

// wrapToPOST wraps a handler to only accept POST requests with a JSON body.
// Requiring the JSON content type keeps the API out of reach of cross-site
// "simple requests" (which are limited to text/plain, form encodings and
// multipart), so another page cannot drive the control plane.
func (ws *WebServer) wrapToPOST(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type must be application/json"})
			return
		}
		fn(w, r)
	}
}

// handleCallBinding handles the callBinding pattern: /api/{Service}/{Method}
func (ws *WebServer) handleCallBinding(w http.ResponseWriter, r *http.Request) {
	// Parse URL: /api/RuleService/ListRules → service=RuleService, method=ListRules
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/"), "/")
	if len(parts) != 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	service, method := parts[0], parts[1]

	// Parse body as JSON array of positional args
	var args []interface{}
	if r.Body != nil && r.ContentLength > 0 {
		if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid args: " + err.Error()})
			return
		}
	}

	result, err := ws.dispatch(service, method, args)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errBadRequest) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	// Return empty object when result is nil (void methods like Shutdown)
	if result == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{})
		return
	}
	// nil slices serialize as null; replace with empty array for JS consumption
	res := result
	rv := reflect.ValueOf(result)
	if rv.Kind() == reflect.Slice && rv.IsNil() {
		res = reflect.MakeSlice(rv.Type(), 0, 0).Interface()
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": res})
}

func (ws *WebServer) dispatch(service, method string, args []interface{}) (interface{}, error) {
	switch service {
	case "RuleService":
		return ws.dispatchRuleService(method, args)
	case "StatsService":
		return ws.dispatchStatsService(method)
	case "LogService":
		return ws.dispatchLogService(method)
	case "SystemService":
		return ws.dispatchSystemService(method, args)
	default:
		return nil, nil
	}
}

// errBadRequest marks failures caused by the caller (bad argument count), so
// handleCallBinding can answer 400 instead of 500.
var errBadRequest = errors.New("bad request")

// requireArgs reports a 400-level error when a method receives fewer positional
// arguments than it needs. Silently returning success here made a malformed
// request (e.g. a hand-written curl) look like it had been applied.
func requireArgs(method string, args []interface{}, min int) error {
	if len(args) >= min {
		return nil
	}
	return fmt.Errorf("%w: %s expects at least %d argument(s), got %d", errBadRequest, method, min, len(args))
}

func (ws *WebServer) dispatchRuleService(method string, args []interface{}) (interface{}, error) {
	switch method {
	case "ListRules":
		return ws.ruleSvc.ListRules(), nil
	case "AddRule":
		if err := requireArgs("AddRule", args, 6); err != nil {
			return nil, err
		}
		err := ws.ruleSvc.AddRule(
			strArg(args, 0), strArg(args, 1), strArg(args, 2),
			strArg(args, 3), strArg(args, 4), strArg(args, 5),
			boolArg(args, 6), boolArg(args, 7), boolArg(args, 8), boolArg(args, 9), boolArg(args, 10),
		)
		return nil, err
	case "RemoveRule":
		if err := requireArgs("RemoveRule", args, 1); err != nil {
			return nil, err
		}
		return nil, ws.ruleSvc.RemoveRule(strArg(args, 0))
	case "PauseRule":
		if err := requireArgs("PauseRule", args, 1); err != nil {
			return nil, err
		}
		return nil, ws.ruleSvc.PauseRule(strArg(args, 0))
	case "ResumeRule":
		if err := requireArgs("ResumeRule", args, 1); err != nil {
			return nil, err
		}
		return nil, ws.ruleSvc.ResumeRule(strArg(args, 0))
	case "UpdateRule":
		if err := requireArgs("UpdateRule", args, 7); err != nil {
			return nil, err
		}
		return nil, ws.ruleSvc.UpdateRule(
			strArg(args, 0), strArg(args, 1), strArg(args, 2),
			strArg(args, 3), strArg(args, 4), strArg(args, 5), strArg(args, 6),
			boolArg(args, 7), boolArg(args, 8), boolArg(args, 9), boolArg(args, 10), boolArg(args, 11),
		)
	}
	return nil, nil
}

func (ws *WebServer) dispatchStatsService(method string) (interface{}, error) {
	switch method {
	case "GetStats":
		return ws.statsSvc.GetStats(), nil
	}
	return nil, nil
}

func (ws *WebServer) dispatchLogService(method string) (interface{}, error) {
	switch method {
	case "GetLogs":
		return ws.logSvc.GetLogs(), nil
	}
	return nil, nil
}

func (ws *WebServer) dispatchSystemService(method string, args []interface{}) (interface{}, error) {
	switch method {
	case "GetStatus":
		return ws.sysSvc.GetStatus(), nil
	case "Shutdown":
		ws.sysSvc.Shutdown()
		return nil, nil
	case "ExportConfig":
		return ws.sysSvc.ExportConfig()
	case "ImportConfig":
		if len(args) < 1 {
			return nil, nil
		}
		return nil, ws.sysSvc.ImportConfig(strArg(args, 0))
	case "GetProxyConfig":
		return ws.sysSvc.GetProxyConfig(), nil
	case "SetProxyConfig":
		if len(args) < 2 {
			return nil, nil
		}
		return nil, ws.sysSvc.SetProxyConfig(ProxyConfigDTO{
			Type:     strArg(args, 0),
			Address:  strArg(args, 1),
			Username: strArg(args, 2),
			Password: strArg(args, 3),
		})
	}
	return nil, nil
}

// boolArg safely extracts a boolean from a position in the args array.
// Missing trailing arguments default to true, matching the rule defaults.
func boolArg(args []interface{}, i int) bool {
	if i >= len(args) || args[i] == nil {
		return true
	}
	switch v := args[i].(type) {
	case bool:
		return v
	case string:
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return true
}

// strArg safely extracts a string from a position in the args array.
func strArg(args []interface{}, i int) string {
	if i >= len(args) || args[i] == nil {
		return ""
	}
	// JSON numbers decode as float64, so handle string conversion
	s, ok := args[i].(string)
	if ok {
		return s
	}
	// Use reflect to get string representation for non-string types
	rv := reflect.ValueOf(args[i])
	if rv.Kind() == reflect.String {
		return rv.String()
	}
	return ""
}

func (ws *WebServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		logger.SysWarnf("ws accept: %v", err)
		return
	}
	defer conn.CloseNow()

	logCh := logger.Subscribe()
	defer logger.Unsubscribe(logCh)

	events := ws.hub.Subscribe()
	defer ws.hub.Unsubscribe(events)

	// Push stats on a timer so the monitor page updates without polling.
	ticker := time.NewTicker(statsPushInterval)
	defer ticker.Stop()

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
		case payload := <-events:
			if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
				return
			}
		case <-ticker.C:
			data, err := json.Marshal(map[string]interface{}{
				"event": EventStatsUpdate,
				"data":  ws.statsSvc.GetStats(),
			})
			if err != nil {
				continue
			}
			if err := conn.Write(ctx, websocket.MessageText, data); err != nil {
				return
			}
		}
	}
}

// statsPushInterval is how often live stats are pushed over the WebSocket.
var statsPushInterval = 2 * time.Second

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
