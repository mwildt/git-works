package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	return NewServer(Tool{
		Name:        "echo",
		Description: "echoes the arguments",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Handler: func(ctx context.Context, arguments json.RawMessage) ToolResult {
			return TextResult("echo: " + string(arguments))
		},
	})
}

func post(t *testing.T, srv *Server, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func TestInitialize(t *testing.T) {
	code, body := post(t, testServer(), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	if code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", code, body)
	}
	var resp rpcResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected error: %+v", resp.Error)
	}
	raw, _ := json.Marshal(resp.Result)
	var result struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name string `json:"name"`
		} `json:"serverInfo"`
		Capabilities map[string]any `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.ProtocolVersion != "2025-06-18" {
		t.Errorf("protocolVersion = %q", result.ProtocolVersion)
	}
	if result.ServerInfo.Name != ServerName {
		t.Errorf("serverInfo.name = %q", result.ServerInfo.Name)
	}
	if _, ok := result.Capabilities["tools"]; !ok {
		t.Error("capabilities.tools missing")
	}
}

func TestNotificationReturns202(t *testing.T) {
	code, body := post(t, testServer(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", code)
	}
	if len(bytes.TrimSpace(body)) != 0 {
		t.Errorf("expected empty body, got %s", body)
	}
}

func TestToolsListAndCall(t *testing.T) {
	srv := testServer()
	code, body := post(t, srv, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if code != http.StatusOK {
		t.Fatalf("tools/list status = %d", code)
	}
	if !strings.Contains(string(body), `"name":"echo"`) {
		t.Errorf("tools/list body missing echo tool: %s", body)
	}

	code, body = post(t, srv, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"msg":"hi"}}}`)
	if code != http.StatusOK {
		t.Fatalf("tools/call status = %d", code)
	}
	if !strings.Contains(string(body), "echo:") || !strings.Contains(string(body), "msg") {
		t.Errorf("tools/call body = %s", body)
	}
}

func TestUnknownToolAndMethod(t *testing.T) {
	srv := testServer()
	_, body := post(t, srv, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`)
	if !strings.Contains(string(body), `"code":-32602`) {
		t.Errorf("unknown tool should return -32602: %s", body)
	}
	_, body = post(t, srv, `{"jsonrpc":"2.0","id":5,"method":"bogus/method"}`)
	if !strings.Contains(string(body), `"code":-32601`) {
		t.Errorf("unknown method should return -32601: %s", body)
	}
}

func TestGetNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	rec := httptest.NewRecorder()
	testServer().ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", rec.Code)
	}
}
