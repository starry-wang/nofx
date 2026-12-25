package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const spotTestURL = "https://testnet.binance.vision/api/v3/"

var (
	spotTestPair   = regexp.MustCompile(`^[A-Z0-9]{5,20}$`)
	spotTestNumber = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,12})?$`)
	spotTestKey    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	spotTestSig    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type spotTestAPI struct{ client *http.Client }

func newSpotTestAPI(rt http.RoundTripper) spotTestAPI {
	return spotTestAPI{client: &http.Client{Transport: rt, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (s *Server) registerSpotTestnet(protected *gin.RouterGroup) {
	api := newSpotTestAPI(&http.Transport{TLSHandshakeTimeout: 5 * time.Second, IdleConnTimeout: 30 * time.Second})
	protected.GET("/spot-testnet/rules", api.rules)
	protected.POST("/spot-testnet/validate", api.validate)
}
func (api spotTestAPI) rules(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	pair := c.Query("symbol")
	if !spotTestPair.MatchString(pair) {
		c.JSON(400, gin.H{"error": "请输入大写现货交易对，如 BTCUSDT"})
		return
	}
	req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, spotTestURL+"exchangeInfo?symbol="+pair, nil)
	res, err := api.client.Do(req)
	if err != nil {
		c.JSON(502, gin.H{"error": "无法连接 Binance 现货测试网"})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		c.JSON(502, gin.H{"error": "测试网规则查询失败，请检查币对和网络"})
		return
	}
	var info struct {
		ServerTime int64 `json:"serverTime"`
		Symbols    []struct {
			Symbol  string   `json:"symbol"`
			Status  string   `json:"status"`
			Base    string   `json:"baseAsset"`
			Quote   string   `json:"quoteAsset"`
			Spot    bool     `json:"isSpotTradingAllowed"`
			Types   []string `json:"orderTypes"`
			Filters []struct {
				Kind     string `json:"filterType"`
				Tick     string `json:"tickSize"`
				Step     string `json:"stepSize"`
				Minimum  string `json:"minQty"`
				Notional string `json:"minNotional"`
			} `json:"filters"`
		} `json:"symbols"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&info) != nil || len(info.Symbols) != 1 || info.Symbols[0].Symbol != pair || info.ServerTime <= 0 {
		c.JSON(502, gin.H{"error": "交易对规则不完整"})
		return
	}
	s := info.Symbols[0]
	result := gin.H{"symbol": s.Symbol, "status": s.Status, "base": s.Base, "quote": s.Quote, "time": info.ServerTime}
	for _, kind := range s.Types {
		if kind == "LIMIT" && s.Spot && s.Status == "TRADING" {
			result["enabled"] = true
		}
	}
	for _, f := range s.Filters {
		switch f.Kind {
		case "PRICE_FILTER":
			result["tick"] = f.Tick
		case "LOT_SIZE":
			result["step"] = f.Step
			result["minQty"] = f.Minimum
		case "NOTIONAL", "MIN_NOTIONAL":
			result["minNotional"] = f.Notional
		}
	}
	c.JSON(200, result)
}

func spotPositive(s string) bool { return spotTestNumber.MatchString(s) && strings.Trim(s, "0.") != "" }
func (api spotTestAPI) validate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	// Secret remains in the browser. Forward only the signed, fixed-shape LIMIT validation.
	var v struct {
		Symbol, Side, Quantity, Price, Key, Signature string
		Timestamp                                     int64
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
	dec.DisallowUnknownFields()
	if dec.Decode(&v) != nil || dec.Decode(&struct{}{}) != io.EOF || !spotTestPair.MatchString(v.Symbol) || (v.Side != "BUY" && v.Side != "SELL") || !spotPositive(v.Price) || !spotPositive(v.Quantity) || !spotTestKey.MatchString(v.Key) || !spotTestSig.MatchString(v.Signature) || v.Timestamp <= 0 {
		c.JSON(400, gin.H{"error": "请检查测试网参数与签名格式"})
		return
	}
	form := url.Values{"symbol": {v.Symbol}, "side": {v.Side}, "type": {"LIMIT"}, "timeInForce": {"GTC"}, "quantity": {v.Quantity}, "price": {v.Price}, "timestamp": {strconv.FormatInt(v.Timestamp, 10)}, "recvWindow": {"5000"}}
	req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, spotTestURL+"order/test", strings.NewReader(form.Encode()+"&signature="+v.Signature))
	req.Header.Set("X-MBX-APIKEY", v.Key)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := api.client.Do(req)
	if err != nil {
		c.JSON(502, gin.H{"error": "测试网连接失败，无法确认校验结果"})
		return
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4096))
	if err == nil && res.StatusCode == 200 && bytes.Equal(bytes.TrimSpace(raw), []byte("{}")) {
		c.JSON(200, gin.H{"validated": true})
		return
	}
	var result struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(raw, &result)
	msg := "测试网未通过校验，请核对订单参数、币对规则及测试网权限"
	switch result.Code {
	case -1021:
		msg = "时间偏差，请重查交易对规则后重试"
	case -1022, -2014, -2015:
		msg = "请核对 HMAC 测试网密钥及测试网交易权限"
	case -1013:
		msg = "价格、数量或名义金额不符合交易对规则"
	}
	c.JSON(422, gin.H{"error": msg, "code": result.Code})
}
