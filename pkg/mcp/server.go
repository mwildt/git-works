package mcp

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

const (
	ProtocolVersion = "2025-06-18"
	ServerName      = "git-works"
	ServerVersion   = "0.1.0"
)

const (
	errParse     = -32700
	errInvalid   = -32600
	errNotFound  = -32601
	errParams    = -32602
	errInternal  = -32603
)

type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type ToolResult struct {
	Content []Content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func TextResult(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}}
}

func ErrorResult(text string) ToolResult {
	return ToolResult{Content: []Content{{Type: "text", Text: text}}, IsError: true}
}

type ToolHandler func(ctx context.Context, arguments json.RawMessage) ToolResult

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Handler     ToolHandler     `json:"-"`
}

// Server implementiert das MCP Streamable-HTTP-Transport als JSON-RPC-2.0-
// Endpunkt (POST). Antworten sind einfache JSON-Objekte; Notifications
// werden mit 202 ohne Body beantwortet.
type Server struct {
	tools map[string]Tool
	order []string
}

func NewServer(tools ...Tool) *Server {
	s := &Server{tools: map[string]Tool{}}
	for _, tool := range tools {
		s.tools[tool.Name] = tool
		s.order = append(s.order, tool.Name)
	}
	return s
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	Id      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	Id      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRPCError(w, nil, errParse, "unable to read request body")
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		writeRPCError(w, nil, errParse, "empty request body")
		return
	}
	if trimmed[0] == '[' {
		s.serveBatch(w, r, []byte(trimmed))
		return
	}
	s.serveSingle(w, r, []byte(trimmed))
}

func (s *Server) serveBatch(w http.ResponseWriter, r *http.Request, body []byte) {
	var requests []rpcRequest
	if err := json.Unmarshal(body, &requests); err != nil {
		writeRPCError(w, nil, errParse, "invalid JSON-RPC batch")
		return
	}
	responses := make([]rpcResponse, 0, len(requests))
	for _, req := range requests {
		if resp, ok := s.dispatch(r.Context(), &req); ok {
			responses = append(responses, *resp)
		}
	}
	if len(responses) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, http.StatusOK, responses)
}

func (s *Server) serveSingle(w http.ResponseWriter, r *http.Request, body []byte) {
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, nil, errParse, "invalid JSON-RPC request")
		return
	}
	if resp, ok := s.dispatch(r.Context(), &req); ok {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// dispatch behandelt eine einzelne JSON-RPC-Nachricht. ok == false bedeutet
// Notification (keine Id) -> keine Antwort.
func (s *Server) dispatch(ctx context.Context, req *rpcRequest) (*rpcResponse, bool) {
	if len(req.Id) == 0 || string(req.Id) == "null" {
		_, _ = s.call(ctx, req)
		return nil, false
	}
	result, rpcErr := s.call(ctx, req)
	resp := &rpcResponse{JSONRPC: "2.0", Id: req.Id}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return resp, true
}

func (s *Server) call(ctx context.Context, req *rpcRequest) (any, *rpcError) {
	if req.JSONRPC != "2.0" {
		return nil, &rpcError{Code: errInvalid, Message: "invalid JSON-RPC version"}
	}
	switch req.Method {
	case "initialize":
		return s.initialize(req.Params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.listTools()}, nil
	case "tools/call":
		return s.callTool(ctx, req)
	default:
		if strings.HasPrefix(req.Method, "notifications/") {
			return nil, nil
		}
		slog.Default().Debug("mcp method not found", "method", req.Method)
		return nil, &rpcError{Code: errNotFound, Message: "method not found: " + req.Method}
	}
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	version := ProtocolVersion
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &p)
	}
	if p.ProtocolVersion != "" {
		version = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": ServerName, "version": ServerVersion},
	}
}

func (s *Server) listTools() []Tool {
	tools := make([]Tool, 0, len(s.order))
	for _, name := range s.order {
		tool := s.tools[name]
		tools = append(tools, Tool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		})
	}
	return tools
}

func (s *Server) callTool(ctx context.Context, req *rpcRequest) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return nil, &rpcError{Code: errParams, Message: "invalid tools/call params"}
	}
	tool, ok := s.tools[p.Name]
	if !ok {
		return nil, &rpcError{Code: errParams, Message: "unknown tool: " + p.Name}
	}
	if tool.Handler == nil {
		return nil, &rpcError{Code: errInternal, Message: "tool has no handler: " + p.Name}
	}
	result := tool.Handler(ctx, p.Arguments)
	return result, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Default().Warn("unable to write mcp response", "error", err)
	}
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	if id == nil {
		id = json.RawMessage("null")
	}
	writeJSON(w, http.StatusOK, &rpcResponse{
		JSONRPC: "2.0",
		Id:      id,
		Error:   &rpcError{Code: code, Message: message},
	})
}
