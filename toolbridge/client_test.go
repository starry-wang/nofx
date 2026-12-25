package toolbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProtocol(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var msg struct {
			ID     int
			Method string
			Params map[string]any
		}
		if json.NewDecoder(r.Body).Decode(&msg) != nil || r.Method != "POST" {
			t.Error("invalid request")
			return
		}
		if msg.Method != "initialize" && (r.Header.Get("Mcp-Session-Id") != "a1" || r.Header.Get("Mcp-Protocol-Version") != "2025-03-26") {
			t.Error("incorrect session")
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch msg.Method {
		case "initialize":
			w.Header().Set("MCP-Session-Id", "a1")
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`)
		case "notifications/initialized":
			if msg.ID != 0 {
				t.Error("notification ID")
			}
			w.WriteHeader(202)
		case "tools/list":
			if msg.Params["cursor"] == nil {
				fmt.Fprint(w, `{"jsonrpc":"2.0","id":2,"result":{"tools":[],"nextCursor":"page2"}}`)
				return
			}
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":3,"result":{"tools":[{"name":"oracle","inputSchema":{"type":"object"}}]}}`)
		case "tools/call":
			if msg.Params["name"] != "oracle" || msg.Params["arguments"].(map[string]any)["topic"] != "btc" {
				t.Error("bad args")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, ": hello\n\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\n"+`data: "result":{"content":[{"type":"text","text":"BTC"}]}}`+"\n\n")
		default:
			t.Errorf("unexpected method %s", msg.Method)
		}
	}))
	defer srv.Close()
	tools, err := (&session{endpoint: srv.URL, client: srv.Client()}).list(context.Background())
	if err != nil || len(tools) != 1 || tools[0].Name != "oracle" {
		t.Fatal(tools, err)
	}
	text, err := (&session{endpoint: srv.URL, client: srv.Client()}).call(context.Background(), "oracle", json.RawMessage(`{"topic":"btc"}`))
	if text != "BTC" || err != nil {
		t.Fatal(text, err)
	}
}
func TestPolicy(t *testing.T) {
	t.Setenv("NOFX_LOCAL_ORACLE", "")
	if _, err := open(localOracle); err == nil {
		t.Fatal("local enabled")
	}
	t.Setenv("NOFX_LOCAL_ORACLE", "1")
	s, err := open(localOracle)
	if err != nil || s.client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("local or redirect policy")
	}
	for _, url := range []string{localOracle + "/", "http://example.com", "https://localhost", "https://u:p@example.com", "https://example.com?token=x"} {
		if _, err := open(url); err == nil {
			t.Error(url)
		}
	}
}
func TestReplyBounds(t *testing.T) {
	for _, raw := range []string{`{"jsonrpc":"2.0","id":1,"result":{}}`, `{"jsonrpc":"2.0","id":2,"error":{"code":-1}}`, strings.Repeat(" ", maxResponse) + `{"jsonrpc":"2.0","id":2,"result":{}}`} {
		if err := readResponse(strings.NewReader(raw), "application/json", 2, &struct{}{}); err == nil {
			t.Error("accepted invalid response")
		}
	}
}
