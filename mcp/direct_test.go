package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDirectNative(t *testing.T) {
	cases := []struct{ provider, tool, final, marker string }{
		{ProviderDirectChat, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"call1","type":"function","function":{"name":"quote","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`, `{"choices":[{"message":{"role":"assistant","content":"verified"},"finish_reason":"stop"}]}`, `"tool_call_id":"call1"`},
		{ProviderDirectResponses, `{"status":"completed","output":[{"type":"function_call","name":"quote","call_id":"call1","arguments":"{}"}]}`, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"verified"}]}]}`, `"type":"function_call_output"`},
		{ProviderDirectAnthropic, `{"content":[{"type":"tool_use","id":"call1","name":"quote","input":{}}],"stop_reason":"tool_use"}`, `{"content":[{"type":"text","text":"verified"}],"stop_reason":"end_turn"}`, `"tool_use_id":"call1"`},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			var n atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/v1"+directPaths[tc.provider] {
					t.Error("endpoint")
				}
				if tc.provider == ProviderDirectAnthropic {
					if r.Header.Get("x-api-key") != "fixture" || r.Header.Get("anthropic-version") == "" || r.Header.Get("Authorization") != "" {
						t.Error("anthropic")
					}
				} else if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("x-api-key") != "" {
					t.Error("bearer")
				}
				raw, _ := io.ReadAll(r.Body)
				s := string(raw)
				if !strings.Contains(s, `"model":"chosen"`) || !strings.Contains(s, "instruction") || strings.Contains(s, "fixture") || strings.Contains(s, "ignored") {
					t.Error("payload")
				}
				switch n.Add(1) {
				case 1:
					if tc.provider == ProviderDirectResponses && !strings.Contains(s, `"store":false`) {
						t.Error("store")
					}
					if tc.provider == ProviderDirectAnthropic && !strings.Contains(s, `"input_schema"`) {
						t.Error("schema")
					}
					fmt.Fprint(w, tc.tool)
				case 2:
					if !strings.Contains(s, tc.marker) || !strings.Contains(s, "quote-result") {
						t.Error("tool result")
					}
					fmt.Fprint(w, tc.final)
				default:
					fmt.Fprint(w, tc.final)
				}
			}))
			defer srv.Close()
			client := NewAIClientByProvider(tc.provider, WithHTTPClient(srv.Client()))
			client.SetAPIKey("fixture", srv.URL+"/v1/", "chosen")
			count := 0
			final, e := client.(*directClient).CallWithTools(context.Background(), "instruction", "prompt", []Function{{Name: "quote", Parameters: json.RawMessage(`{"type":"object"}`)}}, func(_ context.Context, name string, args json.RawMessage) (string, error) {
				count++
				if name != "quote" || string(args) != "{}" {
					t.Fatal("callback")
				}
				return "quote-result", nil
			})
			if e != nil || count != 1 || final != "verified" || n.Load() != 2 {
				t.Fatal(final, e, count, n.Load())
			}
			text, e := client.CallWithRequest(&Request{Model: "ignored", Messages: directSeed("instruction", "prompt")})
			if e != nil || text != "verified" || n.Load() != 3 {
				t.Fatal(e)
			}
		})
	}
}

func TestDirectNoRetry(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			http.Redirect(w, r, "/other", 307)
			return
		}
		http.Error(w, "private upstream content", 429)
	}))
	defer srv.Close()
	c := NewAIClientByProvider(ProviderDirectChat, WithHTTPClient(srv.Client()))
	for _, base := range []string{"http://example.org/v1", srv.URL + "?key=secret", srv.URL + "/v1/messages", srv.URL + "#", srv.URL, srv.URL} {
		c.SetAPIKey("fixture", base, "demo")
		_, e := c.CallWithMessages("", "test")
		if e == nil || strings.Contains(e.Error(), "private") || strings.Contains(e.Error(), "fixture") {
			t.Fatal("error handling")
		}
	}
	if n.Load() != 2 {
		t.Fatal(n.Load())
	}
}
