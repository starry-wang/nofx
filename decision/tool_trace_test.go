package decision

import (
	"context"
	"nofx/store"
	"testing"
)

func TestToolTrace(t *testing.T) {
	x := &store.StrategyExtensions{Enabled: true, Mode: "auto", Skill: "sample", Files: map[string]string{"scripts/example.py": "example"}}
	e := NewStrategyEngine(&store.StrategyConfig{Extensions: x})
	var events []store.ToolEvent
	ctx := WithToolTrace(context.Background(), &events)
	if _, err := e.Complete(ctx, fixtureModel{t: t}, "", "", true); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Name != "scripts/example.py" || events[0].Bytes != 7 || events[0].Status != "ok" {
		t.Fatal(events)
	}
	x.Mode = "fixed"
	x.Files = nil
	x.Endpoint = "not-an-endpoint"
	x.Tool = "sample"
	x.Arguments = []byte(`{}`)
	if _, err := e.ExtensionPrompt(ctx); err == nil || len(events) != 3 || events[1].Name != "SKILL.md" || events[2].Status != "error" {
		t.Fatal(events, err)
	}
}
