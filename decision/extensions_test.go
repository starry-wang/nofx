package decision

import (
	"context"
	"nofx/store"
	"nofx/toolbridge"
	"os"
	"strings"
	"testing"
)

func TestExtensionSkill(t *testing.T) {
	x := &store.StrategyExtensions{Skill: "example"}
	e := NewStrategyEngine(&store.StrategyConfig{Extensions: x})
	ctx := context.Background()
	if s, err := e.ExtensionPrompt(ctx); err != nil || s != "" {
		t.Fatal("default disabled")
	}
	x.Enabled = true
	if s, err := e.ExtensionPrompt(ctx); err != nil || !strings.Contains(s, "example") {
		t.Fatal(err)
	}
	x.Skill = strings.Repeat("x", 65537)
	if _, err := e.ExtensionPrompt(ctx); err == nil {
		t.Fatal("oversized")
	}
}
func TestExtensionOracle(t *testing.T) {
	if os.Getenv("NOFX_LOCAL_ORACLE") != "1" {
		t.Skip()
	}
	x := &store.StrategyExtensions{Enabled: true, Skill: "example", Endpoint: "http://127.0.0.1:8010/mcp", Tool: "oracle_list_topics", Arguments: []byte(`{}`)}
	tools, err := toolbridge.List(context.Background(), x.Endpoint)
	if err != nil || len(tools) < 1 {
		t.Fatal(err)
	}
	e := NewStrategyEngine(&store.StrategyConfig{Extensions: x})
	s, err := e.LiveExtensionPrompt()
	if err != nil || !strings.Contains(s, "btc_crypto") || !strings.Contains(s, "example") {
		t.Fatal(err, len(s))
	}
}
