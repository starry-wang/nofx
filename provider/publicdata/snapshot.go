// Package publicdata reads public USDT perpetual markets. No credentials,
// payment clients, exchange switching or alternative origins are used here.
package publicdata

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Metric struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Value  *float64 `json:"value"`
	Unit   string   `json:"unit"`
	AsOf   string   `json:"asOf"`
	Window string   `json:"window"`
}
type Report struct {
	Symbol   string   `json:"symbol"`
	Venue    string   `json:"venue"`
	AsOf     string   `json:"asOf"`
	Metrics  []Metric `json:"metrics"`
	Warnings []string `json:"warnings"`
}

var ErrUnavailable = errors.New("公开行情不可用")
var ErrInvalid = errors.New("仅支持 BTCUSDT/ETHUSDT 与 okx/binance")

// One bounded in-flight request per valid instrument/venue pair. Cache encoded
// copies so that callers cannot mutate the shared slices or numbers.
type entry struct {
	lock    chan struct{}
	data    []byte
	expires time.Time
	err     error
}
type service struct {
	entries sync.Map
	client  *http.Client
	now     func() time.Time
}

func newService(rt http.RoundTripper) *service {
	return &service{client: &http.Client{Transport: rt, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, now: time.Now}
}

var live = newService(nil)

func Snapshot(ctx context.Context, symbol, venue string) (Report, error) {
	return live.snapshot(ctx, symbol, venue)
}
func (s *service) snapshot(ctx context.Context, symbol, venue string) (Report, error) {
	if (symbol != "BTCUSDT" && symbol != "ETHUSDT") || (venue != "okx" && venue != "binance") {
		return Report{}, ErrInvalid
	}
	v, _ := s.entries.LoadOrStore(symbol+venue, &entry{lock: make(chan struct{}, 1)})
	e := v.(*entry)
	select {
	case <-ctx.Done():
		return Report{}, ctx.Err()
	case e.lock <- struct{}{}:
	}
	defer func() { <-e.lock }()
	now := s.now().UTC()
	var r Report
	if now.Before(e.expires) && json.Unmarshal(e.data, &r) == nil {
		return r, e.err
	}
	coin := strings.TrimSuffix(symbol, "USDT")
	r = Report{Symbol: symbol, Venue: venue, AsOf: now.Format(time.RFC3339), Warnings: []string{}, Metrics: []Metric{
		{Key: "price", Label: "永续最新价", Unit: "USDT", Window: "最新"},
		{Key: "change24h", Label: "涨跌幅", Unit: "%", Window: "滚动24h"},
		{Key: "oi", Label: "未平仓量", Unit: coin, Window: "整点快照"},
		{Key: "oiChange1h", Label: "未平仓量变化", Unit: "%", Window: "相邻整点1h"},
		{Key: "fundingRate", Label: "资金费率", Unit: "%", Window: "交易所当前公布值，非年化"},
		{Key: "takerNet1h", Label: "主动买入额 − 主动卖出额", Unit: "USDT", Window: "上一完整UTC小时"},
	}}
	var wg sync.WaitGroup
	fetch := func(fn func()) { wg.Add(1); go func() { defer wg.Done(); fn() }() }
	// Each goroutine writes a disjoint set of metric slots.
	if venue == "okx" {
		s.okx(ctx, coin+"-USDT-SWAP", now, r.Metrics, fetch)
	} else {
		s.binance(ctx, symbol, now, r.Metrics, fetch)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	for _, m := range r.Metrics {
		if m.Value == nil {
			r.Warnings = append(r.Warnings, m.Label+"：缺失、过期或格式异常")
		}
	}
	ttl := 30 * time.Second
	e.err = nil
	if len(r.Warnings) > 0 {
		ttl = 10 * time.Second
	}
	if len(r.Warnings) == len(r.Metrics) {
		e.err = ErrUnavailable
	}
	e.expires = now.Add(ttl)
	if next := now.Truncate(time.Hour).Add(time.Hour); e.expires.After(next) {
		e.expires = next
	}
	e.data, _ = json.Marshal(r)
	return r, e.err
}
func (s *service) get(ctx context.Context, url string, out any) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false
	}
	res, err := s.client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(b) > 65536 {
		return false
	}
	if strings.HasPrefix(url, okxBase) {
		var data struct {
			Code string
			Data json.RawMessage
		}
		if json.Unmarshal(b, &data) != nil || data.Code != "0" {
			return false
		}
		b = data.Data
	}
	return json.Unmarshal(b, out) == nil
}
func number(v string) float64 {
	n, e := strconv.ParseFloat(v, 64)
	if e != nil || math.IsInf(n, 0) {
		return math.NaN()
	}
	return n
}
func ms(v string) int64 { n, _ := strconv.ParseInt(v, 10, 64); return n }
func (m *Metric) set(v float64, t time.Time) {
	if !math.IsNaN(v) && !math.IsInf(v, 0) {
		m.Value = &v
		m.AsOf = t.UTC().Format(time.RFC3339)
	}
}
func fresh(now time.Time, ts int64) bool {
	age := now.Sub(time.UnixMilli(ts))
	return age >= -15*time.Second && age <= 3*time.Minute
}
func ticker(m []Metric, now time.Time, ts int64, last, open string) {
	p, o := number(last), number(open)
	if !fresh(now, ts) || !(p > 0) {
		return
	}
	m[0].set(p, time.UnixMilli(ts))
	if o > 0 {
		m[1].set((p/o-1)*100, time.UnixMilli(ts))
	}
}
func oi(m []Metric, now time.Time, samples map[int64]string) {
	end := now.Truncate(time.Hour)
	a, b := number(samples[end.UnixMilli()]), number(samples[end.Add(-time.Hour).UnixMilli()])
	if a > 0 {
		m[2].set(a, end)
		if b > 0 {
			m[3].set((a/b-1)*100, end)
		}
	}
}

const okxBase = "https://www.okx.com/api/v5/"
const binanceBase = "https://fapi.binance.com/"

func (s *service) okx(ctx context.Context, id string, now time.Time, m []Metric, fetch func(func())) {
	fetch(func() {
		var rows []struct{ InstId, Last, Open24h, Ts string }
		if s.get(ctx, okxBase+"market/ticker?instId="+id, &rows) && len(rows) == 1 && rows[0].InstId == id {
			v := rows[0]
			ticker(m, now, ms(v.Ts), v.Last, v.Open24h)
		}
	})
	fetch(func() {
		var rows []struct{ InstId, FundingRate, Ts string }
		if s.get(ctx, okxBase+"public/funding-rate?instId="+id, &rows) && len(rows) == 1 && rows[0].InstId == id {
			v := rows[0]
			if fresh(now, ms(v.Ts)) {
				m[4].set(number(v.FundingRate)*100, time.UnixMilli(ms(v.Ts)))
			}
		}
	})
	fetch(func() {
		var rows [][]string
		if !s.get(ctx, okxBase+"rubik/stat/contracts/open-interest-history?instId="+id+"&period=1H&limit=4", &rows) {
			return
		}
		samples := map[int64]string{}
		for _, r := range rows {
			if len(r) >= 3 {
				samples[ms(r[0])] = r[2]
			}
		}
		oi(m, now, samples)
	})
	fetch(func() {
		var rows [][]string
		if !s.get(ctx, okxBase+"rubik/stat/taker-volume-contract?instId="+id+"&period=1H&unit=2&limit=4", &rows) {
			return
		}
		end := now.Truncate(time.Hour)
		for _, r := range rows {
			if len(r) >= 3 && ms(r[0]) == end.Add(-time.Hour).UnixMilli() {
				sell, buy := number(r[1]), number(r[2])
				if sell >= 0 && buy >= 0 {
					m[5].set(buy-sell, end)
				}
				return
			}
		}
	})
}
func (s *service) binance(ctx context.Context, id string, now time.Time, m []Metric, fetch func(func())) {
	fetch(func() {
		var row struct {
			Symbol, LastPrice, OpenPrice string
			CloseTime                    int64
		}
		if s.get(ctx, binanceBase+"fapi/v1/ticker/24hr?symbol="+id, &row) && row.Symbol == id {
			ticker(m, now, row.CloseTime, row.LastPrice, row.OpenPrice)
		}
	})
	fetch(func() {
		var row struct {
			Symbol, LastFundingRate string
			Time                    int64
		}
		if s.get(ctx, binanceBase+"fapi/v1/premiumIndex?symbol="+id, &row) && row.Symbol == id && fresh(now, row.Time) {
			m[4].set(number(row.LastFundingRate)*100, time.UnixMilli(row.Time))
		}
	})
	fetch(func() {
		var rows []struct {
			Symbol, SumOpenInterest string
			Timestamp               int64
		}
		if !s.get(ctx, binanceBase+"futures/data/openInterestHist?symbol="+id+"&period=1h&limit=4", &rows) {
			return
		}
		samples := map[int64]string{}
		for _, r := range rows {
			if r.Symbol == id {
				samples[r.Timestamp] = r.SumOpenInterest
			}
		}
		oi(m, now, samples)
	})
	fetch(func() {
		var rows [][]json.RawMessage
		if !s.get(ctx, binanceBase+"fapi/v1/klines?symbol="+id+"&interval=1h&limit=3", &rows) {
			return
		}
		end := now.Truncate(time.Hour)
		for _, r := range rows {
			if len(r) >= 11 && ms(string(r[0])) == end.Add(-time.Hour).UnixMilli() && ms(string(r[6])) == end.UnixMilli()-1 {
				var total, buy string
				if json.Unmarshal(r[7], &total) != nil || json.Unmarshal(r[10], &buy) != nil {
					return
				}
				t, b := number(total), number(buy)
				if b >= 0 && b <= t {
					m[5].set(2*b-t, end)
				}
				return
			}
		}
	})
}
