package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHistoryBars(t *testing.T) {
	now := time.Date(2026, 1, 1, 1, 0, 0, 0, time.FixedZone("+08", 8*3600))
	for _, days := range []int{201, 565, 1295} {
		offset, calls := 0, 0
		bars, err := loadHistoryBars(context.Background(), "ETH-USDT", days, now, func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			limit, _ := strconv.Atoi(q.Get("limit"))
			cursor := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -offset)
			if q.Get("instId") != "ETH-USDT" || q.Get("bar") != "1Dutc" || q.Get("after") != fmt.Sprint(cursor.UnixMilli()) || limit != min(300, days-offset) {
				t.Fatal(q)
			}
			calls++
			rows := [][]string{}
			for i := 1; i <= limit; i++ {
				offset++
				rows = append(rows, []string{fmt.Sprint(cursor.AddDate(0, 0, -i).UnixMilli()), "1", "1500", "1", strconv.Itoa(offset), "1", "1", "1", "1"})
			}
			data, _ := json.Marshal(rows)
			return fakeHistoryResponse(`{"code":"0","data":` + string(data) + `}`), nil
		})
		if err != nil || len(bars) != days || calls != (days+299)/300 {
			t.Fatal(days, err, calls)
		}
		if bars[days-1].Day != "2025-12-30" || bars[0].Close != float64(days) || bars[days-1].Close != 1 {
			t.Fatal(bars[0], bars[days-1])
		}
	}
}
func fakeHistoryResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}
}
func TestHistoryBarsReject(t *testing.T) {
	now := time.UnixMilli(86400000 * 2)
	row := `["86400000","12","15","11","13","1","1","1","1"]`
	for _, body := range []string{`{`, `{"code":"0","data":[]}`, `{"code":"1","data":[` + row + `]}`, `{"code":"0","data":[` + row + `,` + row + `]}`, `{"code":"0","data":[` + strings.Replace(row, "86400000", "0", 1) + `]}`, `{"code":"0","data":[` + strings.Replace(row, "13", "NaN", 1) + `]}`, `{"code":"0","data":[` + strings.ReplaceAll(row, `"1"`, `"0"`) + `]}`, `{"code":"0","data":[` + row + `]}`} {
		bars, e := loadHistoryBars(context.Background(), "BTC-USDT", 2, now, func(*http.Request) (*http.Response, error) { return fakeHistoryResponse(body), nil })
		if e == nil || bars != nil {
			t.Fatal(body)
		}
	}
	for _, n := range []int{-1, 0, 1296} {
		if _, e := loadHistoryBars(context.Background(), "BTC-USDT", n, now, nil); e == nil {
			t.Fatal(n)
		}
	}
	if _, e := loadHistoryBars(context.Background(), "BTC-USD", 201, now, nil); e == nil {
		t.Fatal("symbol")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := loadHistoryBars(ctx, "BTC-USDT", 201, now, nil); e != context.Canceled {
		t.Fatal(e)
	}
}
func TestHistoryBarsLive(t *testing.T) {
	if os.Getenv("CHECK_OKX") != "1" {
		t.Skip("CHECK_OKX=1 to check real UTC candles")
	}
	for _, symbol := range []string{"BTC-USDT", "ETH-USDT"} {
		bars, err := historyBars(context.Background(), symbol, 1295)
		if err != nil || len(bars) != 1295 {
			t.Fatal(symbol, err)
		}
		t.Logf("%s %d bars %s through %s close %v", symbol, len(bars), bars[0].Day, bars[1294].Day, bars[1294].Close)
	}
}
