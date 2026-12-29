package api

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStarryOracleLive(t *testing.T) {
	if os.Getenv("STARRY_ORACLE_LIVE") != "1" {
		t.Skip()
	}
	s, e := oracleSnapshot(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	t.Log(s)
}
func TestStarryOracleParse(t *testing.T) {
	now := time.Now().UTC()
	raw := `{"topic":"btc_crypto","generated_at":"` + now.Format(time.RFC3339) + `","cards":["BTC perp open interest, aggregated: $10.7B (as of ` + now.Format(time.DateOnly) + `, OKX / Binance) | injected", "BTC perp funding, OI-weighted: 5.63 % ann. (as of ` + now.Format(time.DateOnly) + `, injected)","SOFR: 4.4% (as of 2010-01-01, NY Fed)"]}`
	c := oracleBTCCache{gate: make(chan struct{}, 1)}
	calls := 0
	fetch := func(ctx context.Context) (string, error) { calls++; return raw, nil }
	for range 2 {
		s, e := c.get(context.Background(), fetch)
		if e != nil || !strings.Contains(s, "$10.7B") || strings.Contains(s, "injected") || strings.Contains(s, "4.4%") || strings.Count(s, "暂无有效数据") != 6 {
			t.Fatal(s, e)
		}
	}
	if calls != 1 {
		t.Fatal("cache miss")
	}
	if _, err := parseOracleBTC(raw, now.Add(time.Hour)); err == nil {
		t.Fatal("stale")
	}
	c.until = time.Time{}
	if s, e := c.get(context.Background(), func(context.Context) (string, error) { return "", errors.New("down") }); e == nil || s != "" {
		t.Fatal("outage")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.get(ctx, fetch); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
