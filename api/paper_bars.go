package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"nofx/paper"
)

// Pace all experiments together, including concurrent requests for different symbols.
var historySlot = make(chan struct{}, 1)
var historyClient = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func historyBars(ctx context.Context, symbol string, days int) ([]paper.Bar, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	return loadHistoryBars(ctx, symbol, days, time.Now(), func(req *http.Request) (*http.Response, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case historySlot <- struct{}{}:
			time.AfterFunc(150*time.Millisecond, func() { <-historySlot })
		}
		return historyClient.Do(req)
	})
}

// OKX 'after' is exclusive. Freeze the UTC boundary once and validate each
// timestamp against its expected slot, including the seams between pages.
func loadHistoryBars(ctx context.Context, symbol string, days int, now time.Time, do func(*http.Request) (*http.Response, error)) ([]paper.Bar, error) {
	if (symbol != "BTC-USDT" && symbol != "ETH-USDT") || days < 1 || days > 1295 {
		return nil, errors.New("invalid OKX history request")
	}
	cursor := now.UTC().Truncate(24 * time.Hour)
	bars := make([]paper.Bar, days)
	for n := days; n > 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		limit := n
		if limit > 300 {
			limit = 300
		}
		endpoint := fmt.Sprintf("https://www.okx.com/api/v5/market/history-candles?instId=%s&bar=1Dutc&limit=%d&after=%d", symbol, limit, cursor.UnixMilli())
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		res, err := do(req)
		if err != nil {
			return nil, err
		}
		payload, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		var page struct {
			Code string     `json:"code"`
			Data [][]string `json:"data"`
		}
		if res.StatusCode != 200 || len(payload) >= 1<<20 || json.Unmarshal(payload, &page) != nil || page.Code != "0" || len(page.Data) == 0 || len(page.Data) > limit {
			return nil, fmt.Errorf("bad OKX history page (HTTP %d, code %q)", res.StatusCode, page.Code)
		}
		for _, row := range page.Data {
			cursor = cursor.Add(-24 * time.Hour)
			if len(row) < 9 || row[8] != "1" || row[0] != strconv.FormatInt(cursor.UnixMilli(), 10) {
				return nil, fmt.Errorf("expected closed OKX UTC candle for %s", cursor.Format(time.DateOnly))
			}
			open, e1 := strconv.ParseFloat(row[1], 64)
			closePrice, e2 := strconv.ParseFloat(row[4], 64)
			if e1 != nil || e2 != nil || !(open > 0 && closePrice > 0) || math.IsInf(open+closePrice, 0) {
				return nil, errors.New("invalid OKX candle price")
			}
			n--
			bars[n] = paper.Bar{Day: cursor.Format(time.DateOnly), Open: open, Close: closePrice}
		}
	}
	return bars, nil
}
