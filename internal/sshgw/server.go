package sshgw

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const latestProtocol = "2025-11-25"
const maxRequestBytes = 512 << 10

var supportedProtocols = []string{latestProtocol, "2025-06-18", "2025-03-26", "2024-11-05"}

type object = map[string]any

func Handler(tools *Tools) http.Handler {
	mux := http.NewServeMux()
	// One pattern for all methods: no request passes beside the authentication.
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		caller, status := tools.authenticate(r)
		if status != http.StatusOK {
			if status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="sshgw"`)
			}
			writeJSON(w, status, object{"error": strings.ToLower(http.StatusText(status))})
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		serveMCP(w, r, tools, caller)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if tools == nil {
			writeJSON(w, http.StatusServiceUnavailable, object{"status": "unavailable", "registry_loaded": false})
			return
		}
		body := object{"status": "ok", "registry_loaded": true, "cores": tools.CoreNames(), "rules_sha256": tools.rules.ID(), "tableId": tools.rules.ID()}
		status := http.StatusOK
		if h := tools.decider.Health(); h != nil {
			body["external"] = h
			if h.State == "backoff" || h.State == "recovering" || h.State == "closed" {
				body["status"] = "unavailable"
				status = http.StatusServiceUnavailable
			}
		}
		writeJSON(w, status, body)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.Header.Values("Origin")) != 0 {
			writeJSON(w, http.StatusForbidden, object{"error": "browser origins are disabled"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serveMCP answers an admitted request. The caller is empty if nobody vouches for one.
func serveMCP(w http.ResponseWriter, r *http.Request, tools *Tools, caller string) {
	arrived := time.Now()
	var id json.RawMessage
	sendError := func(status, code int, message string) {
		writeJSON(w, status, object{
			"jsonrpc": "2.0",
			"id":      id,
			"error":   object{"code": code, "message": message},
		})
	}
	send := func(result object) {
		writeJSON(w, http.StatusOK, object{"jsonrpc": "2.0", "id": id, "result": result})
	}

	// Ignore a forwarded Mcp-Session-Id. This endpoint keeps no sessions.
	versions := r.Header.Values("MCP-Protocol-Version")
	if len(versions) > 1 || (len(versions) == 1 && versions[0] != "" && !slices.Contains(supportedProtocols, versions[0])) {
		id = json.RawMessage(`""`)
		sendError(http.StatusBadRequest, -32000, "Bad Request: The MCP-Protocol-Version header value '"+strings.Join(versions, ",")+"' is not supported.")
		return
	}

	if !acceptsBoth(r.Header.Values("Accept")) {
		id = json.RawMessage(`""`)
		sendError(http.StatusNotAcceptable, -32000, "Not Acceptable: Client must accept both application/json and text/event-stream")
		return
	}
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil || media != "application/json" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		sendError(http.StatusBadRequest, -32700, "invalid JSON-RPC message")
		return
	}
	body = bytes.Trim(body, " \t\r\n")
	if len(body) != 0 && body[0] == '[' && json.Valid(body) {
		// The pinned stateless C# host rejects batches before dispatch.
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	req, err := exactFields(body, "jsonrpc", "id", "method", "params")
	if err != nil {
		sendError(http.StatusBadRequest, -32700, "invalid JSON-RPC message")
		return
	}

	var method, version string
	id = req["id"]
	if req["method"] == nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if json.Unmarshal(req["jsonrpc"], &version) != nil || version != "2.0" ||
		json.Unmarshal(req["method"], &method) != nil || method == "" {
		sendError(http.StatusBadRequest, -32600, "invalid JSON-RPC request")
		return
	}
	if id == nil {
		if strings.HasPrefix(method, "notifications/") {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		sendError(http.StatusBadRequest, -32600, "request id is required")
		return
	}
	if first := id[0]; first != '"' && first != '-' && (first < '0' || first > '9') {
		id = nil
		sendError(http.StatusBadRequest, -32600, "request id must be a string or number")
		return
	}
	if !validJSONStrings(body) || checkUniqueJSON(body) != nil {
		sendError(http.StatusOK, -32603, "An error occurred.")
		return
	}

	switch method {
	case "initialize":
		requested, err := initializeVersion(req["params"])
		if err != nil {
			sendError(http.StatusOK, -32602, "invalid initialize parameters")
			return
		}
		negotiated := latestProtocol
		if slices.Contains(supportedProtocols, requested) {
			negotiated = requested
		}
		send(object{
			"protocolVersion": negotiated,
			"capabilities":    object{"logging": object{}, "tools": object{}},
			"serverInfo":      object{"name": "sshgw-mcp", "version": "0.1.0"},
		})
	case "ping":
		send(object{})
	case "tools/list":
		send(object{"tools": catalog(tools != nil && tools.emit != nil, tools != nil && tools.hasWritableServer(), tools != nil && tools.approver != nil)})
	case "tools/call":
		params, err := callParams(req["params"])
		var name string
		if err != nil || json.Unmarshal(params["name"], &name) != nil || name == "" {
			sendError(http.StatusOK, -32603, "An error occurred.")
			return
		}
		if params["task"] != nil && !bytes.Equal(params["task"], []byte("null")) {
			sendError(http.StatusOK, -32600, "Task-augmented requests are not supported. No task store configured.")
			return
		}
		for _, def := range toolDefinitions {
			if def.name != name || name == proposeTool && (tools == nil || tools.approver == nil) {
				continue
			}
			a, err := def.bind(params["arguments"])
			if err == errArgumentShape {
				sendError(http.StatusOK, -32603, "An error occurred.")
				return
			}
			if err != nil || tools == nil {
				send(invocationError(name))
				return
			}
			a.arrived = arrived
			a.identity = caller
			a.callerHint = callerHint(params["_meta"])
			invokeTool(r, tools, name, a, send)
			return
		}
		sendError(http.StatusOK, -32602, "Unknown tool: '"+name+"'")
	default:
		sendError(http.StatusOK, -32601, "method not found")
	}
}

func invocationError(name string) object {
	return toolContent("An error occurred invoking '"+name+"'.", true)
}

func invokeTool(r *http.Request, t *Tools, name string, a arguments, send func(object)) {
	// Recover only around invocation, before the response starts. A failure in
	// validation, policy evaluation or authorization cannot reach SSH.
	result, release := toolResult(r, t, name, a)
	if release != nil {
		defer release()
	}
	send(result)
}

func toolResult(r *http.Request, t *Tools, name string, a arguments) (result object, release func()) {
	defer func() {
		if recover() != nil {
			result = invocationError(name)
		}
	}()

	if name == "list-servers" {
		return toolContent(struct {
			Servers []serverInfo `json:"servers"`
			Count   int          `json:"count"`
		}{t.servers, len(t.servers)}, false), nil
	}
	correlation := strings.Join(r.Header.Values("X-Request-Id"), ",")
	if t.requestCarriesToken(a, correlation) {
		log.Printf("gateway refusal reason=%q", errCarriesToken)
		return toolContent(failureOf(errCarriesToken, errCarriesToken.text), false), nil
	}
	ctx := r.Context()
	admit := func() error {
		var err error
		release, err = t.admit(ctx, a.number["timeout"])
		if err != nil {
			return errBusy
		}
		return nil
	}
	var value any
	var err error
	switch name {
	case "execute-command":
		value, err = t.execute(ctx, a, correlation, peerIP(r.RemoteAddr), admit)
	case proposeTool:
		value = t.propose(ctx, a, correlation)
	case "read_file":
		value, err = t.readFile(ctx, a, admit)
	case "upload":
		value = t.issueUpload(r, a)
	}
	if errors.Is(err, errBusy) {
		return toolContent("SSH gateway busy: no command slot before the deadline", true), nil
	}
	unconfirmed := ""
	if errors.Is(err, errCompletionUnconfirmed) {
		unconfirmed += " " + errCompletionUnconfirmed.Error() + ": the command may have run and its audit record is not confirmed."
	}
	if errors.Is(err, errApprovalUnconfirmed) {
		unconfirmed += " " + errApprovalUnconfirmed.Error() + ": the command may have run and the approver did not confirm its result."
	}
	if unconfirmed != "" {
		return toolContent("An error occurred invoking '"+name+"'."+unconfirmed, true), release
	}
	if err != nil {
		return invocationError(name), release
	}
	result = toolContent(value, false)
	if _, capped := value.(outputFailure); capped {
		result["isError"] = true
	}
	return result, release
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

var errBusy = errors.New("SSH admission deadline exceeded")

func initializeVersion(raw json.RawMessage) (string, error) {
	if raw == nil || isNull(raw) {
		return "", nil
	}
	params, err := exactFields(raw, "protocolVersion", "clientInfo", "capabilities", "_meta")
	if err != nil {
		return "", err
	}
	clientInfo := params["clientInfo"]
	if clientInfo != nil && !isNull(clientInfo) {
		fields, err := exactFields(clientInfo, "name", "version", "title", "description", "websiteUrl", "icons")
		if err != nil {
			return "", err
		}
		for _, field := range []string{"name", "version", "title", "description", "websiteUrl"} {
			if _, err := optionalString(fields[field]); err != nil {
				return "", err
			}
		}
	}
	for _, name := range []string{"capabilities", "_meta"} {
		if value := params[name]; value != nil && !isNull(value) && value[0] != '{' {
			return "", errArgumentShape
		}
	}
	return optionalString(params["protocolVersion"])
}

func callParams(raw json.RawMessage) (jsonFields, error) {
	params, err := exactFields(raw, "name", "arguments", "task", "_meta")
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"arguments", "task", "_meta"} {
		if value := params[name]; value != nil && !isNull(value) && value[0] != '{' {
			return nil, errArgumentShape
		}
	}
	return params, nil
}

func acceptsBoth(values []string) bool {
	want := [2]string{"application/json", "text/event-stream"}
	var weight [2]int
	var accepted [2]bool
	for _, value := range values {
		for _, entry := range strings.Split(value, ",") {
			media, parameters, err := mime.ParseMediaType(entry)
			if err != nil {
				continue
			}
			q := 1.0
			if raw, ok := parameters["q"]; ok {
				q, err = strconv.ParseFloat(raw, 64)
				if err != nil || q < 0 || q > 1 {
					continue
				}
			}
			for i, target := range want {
				family, _, _ := strings.Cut(target, "/")
				match := 0
				switch media {
				case "*/*":
					match = 1
				case family + "/*":
					match = 2
				case target:
					match = 3
				}
				if match != 0 && match >= weight[i] {
					weight[i], accepted[i] = match, q > 0
				}
			}
		}
	}
	return accepted[0] && accepted[1]
}
