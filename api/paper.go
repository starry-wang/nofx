package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"io"
	"math"
	"net/http"
	"nofx/decision"
	"nofx/paper"
	"nofx/store"
	"strconv"
	"strings"
	"sync"
	"time"
)

type experimentConfig struct {
	Name   string  `json:"name"`
	Symbol string  `json:"symbol"`
	Cap    float64 `json:"cap"`
	Fee    float64 `json:"fee"`
	Slip   float64 `json:"slip"`
	Model  string  `json:"model"`
	Cost   float64 `json:"cost"`
}
type experiment struct {
	experimentConfig
	ID        string          `json:"id"`
	Version   int             `json:"version"`
	Day       string          `json:"day"`
	Remaining int             `json:"remaining"`
	Accounts  []paper.Account `json:"accounts"`
}

type paperService struct {
	s       *Server
	candles func(context.Context, string) ([]paper.Bar, error)
	locks   sync.Map
}

func okxBars(ctx context.Context, symbol string) ([]paper.Bar, error) {
	if symbol != "BTC-USDT" && symbol != "ETH-USDT" {
		return nil, errors.New("symbol")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.okx.com/api/v5/market/candles?instId="+symbol+"&bar=1Dutc&limit=300", nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var data struct {
		Data [][]string `json:"data"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&data) != nil {
		return nil, errors.New("upstream")
	}
	var bars []paper.Bar
	var last int64
	for i := len(data.Data) - 1; i >= 0; i-- {
		r := data.Data[i]
		if len(r) < 9 || r[8] != "1" {
			continue
		}
		stamp, e := strconv.ParseInt(r[0], 10, 64)
		o, e1 := strconv.ParseFloat(r[1], 64)
		cl, e2 := strconv.ParseFloat(r[4], 64)
		if e != nil || e1 != nil || e2 != nil || !(o > 0 && cl > 0) || math.IsInf(o+cl, 0) || stamp%86400000 != 0 || (last != 0 && stamp-last != 86400000) || stamp+86400000 > time.Now().UnixMilli() {
			return nil, errors.New("bar")
		}
		bars = append(bars, paper.Bar{Day: time.UnixMilli(stamp).UTC().Format("2006-01-02"), Open: o, Close: cl})
		last = stamp
	}
	if len(bars) < 260 {
		return nil, errors.New("history")
	}
	return bars, nil
}

func (s *Server) registerPaper(g *gin.RouterGroup) {
	p := &paperService{s: s, candles: okxBars}
	g.GET("/paper", p.handle)
	g.POST("/paper", p.handle)
	g.POST("/paper/:id/step", p.handle)
}
func failPaper(c *gin.Context, status int, message string) { c.JSON(status, gin.H{"error": message}) }

const paperSchema = `CREATE TABLE IF NOT EXISTS paper_runs(id TEXT PRIMARY KEY,owner TEXT NOT NULL,version INTEGER NOT NULL,state TEXT NOT NULL,bars TEXT NOT NULL)`

func (p *paperService) handle(c *gin.Context) {
	uid := c.GetString("user_id")
	if uid == "" {
		failPaper(c, 401, "请登录")
		return
	}
	db := p.s.store.DB()
	if _, err := db.Exec(paperSchema); err != nil {
		failPaper(c, 500, "无法初始化模拟库")
		return
	}
	if c.Request.Method == "GET" {
		models, err := p.s.store.AIModel().List(uid)
		if err != nil {
			failPaper(c, 500, "读取模型失败")
			return
		}
		available := []gin.H{}
		for _, m := range models {
			if m.Enabled && m.UserID == uid && m.APIKey != "" {
				available = append(available, gin.H{"id": m.ID, "name": m.Name})
			}
		}
		rows, err := db.Query(`SELECT state FROM paper_runs WHERE owner=? ORDER BY rowid DESC`, uid)
		if err != nil {
			failPaper(c, 500, "读取失败")
			return
		}
		defer rows.Close()
		runs := []json.RawMessage{}
		for rows.Next() {
			var raw string
			if rows.Scan(&raw) != nil || !json.Valid([]byte(raw)) {
				failPaper(c, 500, "数据异常")
				return
			}
			runs = append(runs, json.RawMessage(raw))
		}
		if rows.Err() != nil {
			failPaper(c, 500, "读取中断")
			return
		}
		c.JSON(200, gin.H{"runs": runs, "models": available})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	id := c.Param("id")
	if id == "" {
		var cfg experimentConfig
		if c.ShouldBindJSON(&cfg) != nil || strings.TrimSpace(cfg.Name) == "" || len(cfg.Name) > 128 || (cfg.Symbol != "BTC-USDT" && cfg.Symbol != "ETH-USDT") || cfg.Cap <= 0 || cfg.Cap > 1 || cfg.Fee < 0 || cfg.Fee > 100 || cfg.Slip < 0 || cfg.Slip > 100 || cfg.Cost < 0 || cfg.Cost > 100 {
			failPaper(c, 400, "请检查名称、仓位与成本参数")
			return
		}
		modes := []string{"hold", "ma200", "momentum"}
		if cfg.Model != "" {
			m, err := p.s.store.AIModel().Get(uid, cfg.Model)
			if err != nil || m == nil || m.UserID != uid || !m.Enabled || m.APIKey == "" {
				failPaper(c, 400, "当前账号模型不可用")
				return
			}
			modes = append(modes, "ai", "hybrid")
		}
		bars, err := p.candles(c.Request.Context(), cfg.Symbol)
		if err != nil || len(bars) <= 200 {
			failPaper(c, 502, "OKX 日线获取失败或不完整，未创建实验")
			return
		}
		run := experiment{experimentConfig: cfg, ID: uuid.NewString(), Day: bars[199].Day, Remaining: len(bars) - 200}
		for _, m := range modes {
			a := paper.New(m)
			a.History = []paper.Point{}
			run.Accounts = append(run.Accounts, a)
		}
		raw, _ := json.Marshal(run)
		data, _ := json.Marshal(bars)
		if _, err = db.Exec(`INSERT INTO paper_runs(id,owner,version,state,bars) VALUES(?,?,0,?,?)`, run.ID, uid, string(raw), string(data)); err != nil {
			failPaper(c, 500, "实验保存失败")
			return
		}
		c.JSON(200, run)
		return
	}
	var in struct {
		Steps   int  `json:"steps"`
		Version *int `json:"version"`
	}
	if c.ShouldBindJSON(&in) != nil || in.Version == nil || (in.Steps != 1 && in.Steps != 20) {
		failPaper(c, 400, "步数或版本不正确")
		return
	}
	if _, busy := p.locks.LoadOrStore(id, true); busy {
		failPaper(c, 409, "正在推进中")
		return
	}
	defer p.locks.Delete(id)
	var raw, data string
	var run experiment
	var bars []paper.Bar
	if db.QueryRow(`SELECT state,bars FROM paper_runs WHERE id=? AND owner=?`, id, uid).Scan(&raw, &data) != nil {
		failPaper(c, 404, "实验不存在")
		return
	}
	if json.Unmarshal([]byte(raw), &run) != nil || json.Unmarshal([]byte(data), &bars) != nil || run.Version != *in.Version || run.Remaining <= 0 || len(bars)-run.Remaining < 200 {
		failPaper(c, 409, "已结束或已更新，请刷新")
		return
	}
	if run.Model != "" && in.Steps != 1 {
		failPaper(c, 400, "模型实验仅逐日推进")
		return
	}
	for j := 0; j < in.Steps && run.Remaining > 0; j++ {
		i := len(bars) - run.Remaining
		target, cost, reason := 0., 0., ""
		for _, a := range run.Accounts {
			if (a.Mode == "ai" || a.Mode == "hybrid") && !a.Halt {
				var err error
				target, reason, err = p.advice(c, uid, run, bars[:i])
				if err != nil {
					failPaper(c, 502, "模型未返回有效仓位，实验未推进；服务商仍可能计费")
					return
				}
				cost = run.Cost
				break
			}
		}
		for k := range run.Accounts {
			a := &run.Accounts[k]
			charge := 0.
			if (a.Mode == "ai" || a.Mode == "hybrid") && !a.Halt {
				charge = cost
			}
			if err := paper.Step(a, bars, i, run.Cap, run.Fee, run.Slip, target, charge, reason); err != nil {
				failPaper(c, 422, "资金或模拟参数异常，未推进")
				return
			}
		}
		run.Remaining--
		run.Day = bars[i].Day
	}
	run.Version++
	next, err := json.Marshal(run)
	if err != nil {
		failPaper(c, 500, "净值异常")
		return
	}
	res, err := db.Exec(`UPDATE paper_runs SET state=?,version=? WHERE id=? AND owner=? AND version=?`, string(next), run.Version, id, uid, *in.Version)
	if err != nil {
		failPaper(c, 500, "保存异常")
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		failPaper(c, 409, "版本冲突")
		return
	}
	c.JSON(200, run)
}
func (p *paperService) advice(c *gin.Context, uid string, run experiment, past []paper.Bar) (float64, string, error) {
	prices := []float64{}
	for _, v := range past[len(past)-200:] {
		prices = append(prices, v.Close)
	}
	data, _ := json.Marshal(prices)
	answer, err := p.s.runRealAITest(c, decision.NewStrategyEngine(&store.StrategyConfig{}), uid, run.Model, "仅用于模拟，禁止调用外部数据。根据过去200日收盘价给出多头仓位，严格返回JSON对象，target为0到1之间的小数，reason为简短中文理由。", fmt.Sprintf("%s prices=%s", run.Symbol, data))
	var out struct {
		Target *float64 `json:"target"`
		Reason string   `json:"reason"`
	}
	if err != nil || json.Unmarshal([]byte(answer), &out) != nil || out.Target == nil || *out.Target < 0 || *out.Target > 1 || len(out.Reason) > 1500 || strings.TrimSpace(out.Reason) == "" {
		return 0, "", errors.New("model")
	}
	return *out.Target, out.Reason, nil
}
