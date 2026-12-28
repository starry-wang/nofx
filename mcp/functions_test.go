package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"nofx/mcp"
	"nofx/mcp/provider"
	"strings"
	"testing"
)

func TestCallWithTools(t *testing.T) {
	for _, test := range []struct {
		mode            string
		requests, calls int
		fail            bool
	}{
		{"direct", 1, 0, false}, {"roundtrip", 2, 1, false}, {"toolerror", 1, 1, true}, {"unknown", 1, 0, true}, {"roundlimit", 3, 2, true}, {"calllimit", 1, 0, true}, {"httpfail", 1, 0, true},
	} {
		t.Run(test.mode, func(t *testing.T) {
			requests, calls := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-only" {
					t.Error("wrong endpoint or auth")
				}
				var input struct {
					Messages []map[string]any `json:"messages"`
					Tools    []struct {
						Function mcp.Function `json:"function"`
					} `json:"tools"`
					Choice string `json:"tool_choice"`
				}
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.Tools) != 1 || input.Tools[0].Function.Name != "quote" {
					t.Error("invalid tool definition")
					return
				}
				if requests == 3 && input.Choice != "none" {
					t.Error("last round should require answer")
				}
				if requests > 1 {
					if len(input.Messages) != requests*2 || input.Messages[2]["reasoning_content"] != "fixture" || input.Messages[3]["role"] != "tool" || input.Messages[3]["tool_call_id"] != "1-0" || input.Messages[3]["content"] != "data" {
						t.Error("tool continuation lost")
					}
				}
				if test.mode == "httpfail" {
					http.Error(w, "test-only", 400)
					return
				}
				if test.mode == "direct" || test.mode == "roundtrip" && requests == 2 {
					fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}]}`)
					return
				}
				name := "quote"
				if test.mode == "unknown" {
					name = "other"
				}
				n := 1
				if test.mode == "calllimit" {
					n = 5
				}
				var batch []map[string]any
				for j := 0; j < n; j++ {
					batch = append(batch, map[string]any{"id": fmt.Sprintf("%d-%d", requests, j), "type": "function", "function": map[string]string{"name": name, "arguments": `{"id":1}`}})
				}
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": nil, "reasoning_content": "fixture", "tool_calls": batch}}}})
			}))
			defer srv.Close()
			client := provider.NewDeepSeekClientWithOptions(mcp.WithHTTPClient(srv.Client()), mcp.WithBaseURL(srv.URL), mcp.WithAPIKey("test-only")).(*provider.DeepSeekClient)
			got, err := client.CallWithTools(context.Background(), "system", "user", []mcp.Function{{Name: "quote", Parameters: json.RawMessage(`{"type":"object"}`)}}, func(ctx context.Context, name string, args json.RawMessage) (string, error) {
				calls++
				if name != "quote" || string(args) != `{"id":1}` {
					t.Error("incorrect call")
				}
				if test.mode == "toolerror" {
					return "", errors.New("test-only")
				}
				return "data", nil
			})
			srv.Close()
			if test.fail != (err != nil) || err == nil && got != "done" || requests != test.requests || calls != test.calls || err != nil && strings.Contains(err.Error(), "test-only") {
				t.Fatalf("unexpected result (%q,%v) requests=%d calls=%d", got, err, requests, calls)
			}
		})
	}
}
