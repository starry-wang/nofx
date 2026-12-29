package publicdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fixture func(*http.Request) (*http.Response, error)

func (f fixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestPublicFixtures(t *testing.T) {
	now := time.Date(2026, 1, 2, 1, 30, 0, 0, time.UTC)
	ts := now.UnixMilli()
	end := now.Truncate(time.Hour).UnixMilli()
	start := end - 3600000
	var requests atomic.Int32
	s := newService(fixture(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		var b string
		switch r.URL.Path {
		case "/api/v5/market/ticker":
			b = fmt.Sprintf(`[{"instId":"BTC-USDT-SWAP","ts":"%d","last":"110","open24h":"100"}]`, ts)
		case "/api/v5/public/funding-rate":
			b = fmt.Sprintf(`[{"instId":"BTC-USDT-SWAP","ts":"%d","fundingRate":"0"}]`, ts)
		case "/api/v5/rubik/stat/contracts/open-interest-history":
			b = fmt.Sprintf(`[["%d","9999","12"],["%d","9999","10"]]`, end, start)
		case "/api/v5/rubik/stat/taker-volume-contract":
			if r.URL.Query().Get("unit") != "2" {
				t.Error("quote unit")
			}
			b = fmt.Sprintf(`[["%d","1","99"],["%d","15","10"]]`, end, start)
		case "/fapi/v1/ticker/24hr":
			b = fmt.Sprintf(`{"symbol":"BTCUSDT","closeTime":%d,"lastPrice":"110","openPrice":"100"}`, ts)
		case "/fapi/v1/premiumIndex":
			b = fmt.Sprintf(`{"symbol":"BTCUSDT","time":%d,"lastFundingRate":"0"}`, ts)
		case "/futures/data/openInterestHist":
			b = fmt.Sprintf(`[{"timestamp":%d,"symbol":"BTCUSDT","sumOpenInterest":"10"},{"timestamp":%d,"symbol":"BTCUSDT","sumOpenInterest":"12"}]`, start, end)
		case "/fapi/v1/klines":
			b = fmt.Sprintf(`[[%d,0,0,0,0,0,%d,"25",0,0,"10"]]`, start, end-1)
		default:
			t.Error(r.URL.Path)
		}
		if r.URL.Host == "www.okx.com" {
			b = `{"code":"0","data":` + b + `}`
		} else if r.URL.Host != "fapi.binance.com" {
			t.Error("unexpected host")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(b))}, nil
	}))
	s.now = func() time.Time { return now }
	for _, venue := range []string{"okx", "binance"} {
		for i := 0; i < 2; i++ {
			r, err := s.snapshot(context.Background(), "BTCUSDT", venue)
			if err != nil || len(r.Warnings) > 0 {
				t.Fatal(err, r)
			}
			for j, v := range []float64{110, 10, 12, 20, 0, -5} {
				if math.Abs(*r.Metrics[j].Value-v) > 1e-6 {
					t.Fatal(j, *r.Metrics[j].Value)
				}
			}
			*r.Metrics[0].Value = 0
		}
	}
	if requests.Load() != 8 {
		t.Fatal("cache")
	}
	now = now.Add(10 * time.Minute)
	p, e := s.snapshot(context.Background(), "BTCUSDT", "okx")
	if e != nil || p.Metrics[0].Value != nil || p.Metrics[4].Value != nil || p.Metrics[5].Value == nil {
		t.Fatal("staleness")
	}
	now = now.Add(2 * time.Hour)
	p, e = s.snapshot(context.Background(), "BTCUSDT", "binance")
	if e != ErrUnavailable || len(p.Warnings) != 6 {
		t.Fatal("staleness")
	}
}
func TestPublicOffline(t *testing.T) {
	var calls atomic.Int32
	s := newService(fixture(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://invalid.example/"}}, Body: http.NoBody}, nil
	}))
	if _, err := s.snapshot(context.Background(), "ETHUSDT", "other"); err != ErrInvalid {
		t.Fatal(err)
	}
	r, err := s.snapshot(context.Background(), "ETHUSDT", "okx")
	if err != ErrUnavailable || calls.Load() != 4 || len(r.Warnings) != 6 {
		t.Fatal(r, err)
	}
	for _, m := range r.Metrics {
		if m.Value != nil {
			t.Fatal(m)
		}
	}
}
func TestPublicLive(t *testing.T) {
	if os.Getenv("CHECK_PUBLICDATA") != "1" {
		t.Skip("opt-in")
	}
	for _, v := range []string{"okx", "binance"} {
		for _, sym := range []string{"BTCUSDT", "ETHUSDT"} {
			r, e := Snapshot(context.Background(), sym, v)
			raw, _ := json.Marshal(r)
			t.Log(string(raw))
			if e != nil || len(r.Warnings) > 0 {
				t.Error(e, r.Warnings)
			}
		}
	}
}

func TestBinanceBlocked(t *testing.T) {
	for _, status := range []int{403, 418, 429, 451} {
		var n atomic.Int32
		s := newService(fixture(func(r *http.Request) (*http.Response, error) {
			n.Add(1)
			if r.URL.Host != "fapi.binance.com" {
				t.Error("venue changed")
			}
			return &http.Response{StatusCode: status, Body: http.NoBody}, nil
		}))
		report, e := s.snapshot(context.Background(), "ETHUSDT", "binance")
		if e != ErrUnavailable || n.Load() != 4 || len(report.Warnings) != 6 {
			t.Fatal(n.Load(), report, e)
		}
		for _, w := range report.Warnings {
			if !strings.Contains(w, fmt.Sprint(status)) {
				t.Fatal(w)
			}
		}
	}
}
func TestBinanceRetry(t *testing.T) {
	var n atomic.Int32
	s := newService(fixture(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != binanceBase+"fapi/v1/ticker/24hr?symbol=BTCUSDT" {
			t.Error("request changed")
		}
		if n.Add(1) == 1 {
			return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"symbol":"BTCUSDT"}`))}, nil
	}))
	var body struct{ Symbol string }
	if !s.get(context.Background(), binanceBase+"fapi/v1/ticker/24hr?symbol=BTCUSDT", &body, make([]Metric, 2)) || body.Symbol != "BTCUSDT" || n.Load() != 2 {
		t.Fatal(body)
	}
}
