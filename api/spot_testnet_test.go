package api

import (
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type spotTestRT func(*http.Request) (*http.Response, error)

func (f spotTestRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSpotTestnetOnly(t *testing.T) {
	const body = `{"symbol":"BTCUSDT","side":"BUY","quantity":"0.001","price":"50000","key":"mockkeyonly0000000000","timestamp":123,"signature":"` + `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	for _, tc := range []struct {
		name              string
		payload           string
		up, status, calls int
	}{{"test", body, 200, 200, 1}, {"redirect", body, 307, 422, 1}, {"reject", body, 400, 422, 1}, {"zero", strings.Replace(body, "0.001", "0.0", 1), 200, 400, 0}, {"extra", strings.Replace(body, `{"symbol"`, `{"url":"example","symbol"`, 1), 200, 400, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			a := newSpotTestAPI(spotTestRT(func(r *http.Request) (*http.Response, error) {
				n++
				if r.URL.String() != "https://testnet.binance.vision/api/v3/order/test" || r.Method != "POST" || r.Header.Get("X-MBX-APIKEY") != "mockkeyonly0000000000" {
					t.Fatal("unexpected endpoint")
				}
				raw, _ := io.ReadAll(r.Body)
				if !strings.HasPrefix(string(raw), "price=50000&quantity=0.001&recvWindow=5000&side=BUY&symbol=BTCUSDT&timeInForce=GTC&timestamp=123&type=LIMIT&signature=") {
					t.Fatal("parameter order")
				}
				return &http.Response{StatusCode: tc.up, Header: http.Header{"Location": []string{"https://example.org/"}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			}))
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/validate", strings.NewReader(tc.payload))
			a.validate(c)
			if n != tc.calls || rec.Code != tc.status || strings.Contains(rec.Body.String(), "mockkey") {
				t.Fatal(n, rec.Code)
			}
		})
	}
}
func TestSpotTestnetRules(t *testing.T) {
	a := newSpotTestAPI(spotTestRT(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://testnet.binance.vision/api/v3/exchangeInfo?symbol=BTCUSDT" || r.Method != "GET" {
			t.Fatal("endpoint")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"serverTime":123,"symbols":[{"symbol":"BTCUSDT","status":"TRADING","isSpotTradingAllowed":true,"orderTypes":["LIMIT"],"filters":[{"filterType":"PRICE_FILTER","tickSize":"0.01"}]}]}`))}, nil
	}))
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "/rules?symbol=BTCUSDT", nil)
	a.rules(c)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tick":"0.01"`) || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatal(rec.Body.String())
	}
}
