package decision

import (
	"context"
	"encoding/json"
	"nofx/mcp"
	"nofx/store"
	"strings"
	"testing"
)

type fixtureModel struct {
	mcp.AIClient
	t *testing.T
}

func (f fixtureModel) CallWithMessages(string, string) (string, error) { return "plain", nil }
func (f fixtureModel) CallWithTools(ctx context.Context, _, _ string, tools []mcp.Function, call func(context.Context, string, json.RawMessage) (string, error)) (string, error) {
	if len(tools) != 1 || tools[0].Name != "skill_read" {
		f.t.Fatal("unexpected tools")
	}
	return call(ctx, "skill_read", json.RawMessage(`{"path":"scripts/example.py"}`))
}
func TestAutoPackage(t *testing.T) {
	x := &store.StrategyExtensions{Enabled: true, Mode: "auto", Skill: "Analysis", Files: map[string]string{"scripts/example.py": "return text only"}}
	e := NewStrategyEngine(&store.StrategyConfig{Extensions: x})
	ctx := context.Background()
	prompt, err := e.ExtensionPrompt(ctx)
	if err != nil || strings.Contains(prompt, "return text only") {
		t.Fatal("eager load")
	}
	for _, live := range []bool{false, true} {
		out, err := e.Complete(ctx, fixtureModel{t: t}, "", prompt, live)
		if err != nil || live != (out == "return text only") {
			t.Fatal(err, out)
		}
	}
	x.Files["scripts/../other.py"] = "invalid"
	if x.Validate() == nil {
		t.Fatal("invalid path")
	}
}
