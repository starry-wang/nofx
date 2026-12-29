package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"nofx/toolbridge"
)

// No account state, strategy or credentials are ever sent to this endpoint.
func fetchOracleBTC(ctx context.Context) (string, error) {
	return toolbridge.Call(ctx, "https://oracle.komako.me/mcp", "oracle_snapshot", json.RawMessage(`{"topic":"btc"}`))
}

type oracleBTCCache struct {
	gate  chan struct{}
	value string
	err   error
	until time.Time
}

var btcCache = oracleBTCCache{gate: make(chan struct{}, 1)}

func oracleSnapshot(ctx context.Context) (string, error) { return btcCache.get(ctx, fetchOracleBTC) }
func (c *oracleBTCCache) get(ctx context.Context, fetch func(context.Context) (string, error)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 70*time.Second)
	defer cancel()
	select {
	case c.gate <- struct{}{}:
		defer func() { <-c.gate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if time.Now().Before(c.until) {
		return c.value, c.err
	}
	raw, err := fetch(ctx)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	now := time.Now().UTC()
	value := ""
	if err == nil {
		value, err = parseOracleBTC(raw, now)
	}
	ttl := 5 * time.Minute
	if err != nil {
		err = errors.New("Digital Oracle BTC 快照不可用，请稍后重试")
		ttl = 20 * time.Second
	}
	c.value, c.err, c.until = value, err, now.Add(ttl)
	return value, err
}

// Parse only known scalar facts; provider prose and other cards never enter prompts.
var oracleFact = regexp.MustCompile(`^([+-]?\$?[0-9][0-9,]*(?:\.[0-9]+)?(?:[KMBT]| ?%(?: ann\.)?)?) \(as of (\d{4}-\d{2}-\d{2}), ([^()]+)\)$`)

func parseOracleBTC(raw string, now time.Time) (string, error) {
	var s struct {
		Topic     string    `json:"topic"`
		Generated time.Time `json:"generated_at"`
		Cards     []string  `json:"cards"`
	}
	if json.Unmarshal([]byte(raw), &s) != nil || s.Topic != "btc_crypto" || now.Sub(s.Generated) > 30*time.Minute || s.Generated.After(now.Add(2*time.Minute)) {
		return "", errors.New("invalid or stale BTC snapshot")
	}
	lines := []string{"Digital Oracle · BTC · 生成于 " + s.Generated.UTC().Format(time.RFC3339) + "（各指标日期不同，仅供当前研究）"}
	count := 0
	for _, spec := range []struct {
		label, field, source string
		days                 int
	}{
		{"BTC 现货", "Bitcoin spot", "Yahoo BTC-USD", 4},
		{"BTC 永续 OI", "BTC perp open interest, aggregated", "", 1},
		{"BTC 资金费率（OI 加权年化）", "BTC perp funding, OI-weighted", "", 1},
		{"美元稳定币供应", "USD stablecoin supply", "DefiLlama", 4},
		{"DeFi TVL", "DeFi TVL (all chains)", "DefiLlama", 4},
		{"隔夜逆回购用量", "ON RRP usage", "NY Fed", 10},
		{"SOFR", "SOFR", "NY Fed", 10},
	} {
		value := "暂无有效数据"
		for _, card := range s.Cards {
			head, _, _ := strings.Cut(card, " | ")
			tail, ok := strings.CutPrefix(head, spec.field+": ")
			if !ok {
				continue
			}
			m := oracleFact.FindStringSubmatch(tail)
			if m == nil {
				continue
			}
			day, e := time.Parse(time.DateOnly, m[2])
			if e != nil || day.After(s.Generated) || s.Generated.Sub(day) >= time.Duration(spec.days+1)*24*time.Hour {
				continue
			}
			if spec.source == "" {
				if !oracleVenues(m[3]) {
					continue
				}
			} else if spec.source != m[3] {
				continue
			}
			value = fmt.Sprintf("%s · %s · %s", m[1], m[2], m[3])
			count++
			break
		}
		lines = append(lines, spec.label+"："+value)
	}
	if count == 0 {
		return "", errors.New("no supported BTC data")
	}
	return strings.Join(lines, "\n"), nil
}
func oracleVenues(s string) bool {
	seen := map[string]bool{}
	for _, v := range strings.Split(s, " / ") {
		if seen[v] || (v != "OKX" && v != "Bybit" && v != "Binance") {
			return false
		}
		seen[v] = true
	}
	return true
}
