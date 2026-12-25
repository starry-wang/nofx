package toolbridge

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestOracleTimeoutScope(t *testing.T) {
	for _, endpoint := range []string{localOracle, "https://oracle.komako.me/mcp"} {
		if callBudget(endpoint, "oracle_snapshot") != 70*time.Second || callBudget(endpoint, "oracle_signal") != timeout || callBudget(endpoint+"/other", "oracle_snapshot") != timeout {
			t.Fatal("unexpected Oracle timeout scope")
		}
	}
}

func TestDigitalOracleLive(t *testing.T) {
	if os.Getenv("NOFX_TEST_ORACLE") != "1" {
		t.Skip("opt-in network test")
	}
	for _, endpoint := range []string{localOracle, "https://oracle.komako.me/mcp"} {
		t.Run(endpoint, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			start := time.Now()
			tools, err := List(ctx, endpoint)
			raw, _ := json.Marshal(tools)
			t.Logf("list %d tools %d bytes in %v: %v", len(tools), len(raw), time.Since(start), err)
			if err != nil {
				t.FailNow()
			}
			start = time.Now()
			out, err := Call(ctx, endpoint, "oracle_snapshot", []byte(`{"topic":"btc_crypto"}`))
			t.Logf("snapshot %d bytes in %v: %v", len(out), time.Since(start), err)
			if err != nil || len(out) == 0 {
				t.FailNow()
			}
		})
	}
}
