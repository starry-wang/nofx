package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"nofx/paper"
)

const dailyVersion = "daily-v2"
const dayLayout = "2006-01-02"

// Follow is a new virtual ledger, never a continuation of backtest equity.
func (p *paperService) follow(c *gin.Context) {
	uid, id := c.GetString("user_id"), c.Param("id")
	if uid == "" {
		failPaper(c, 401, "请登录")
		return
	}
	var in struct {
		Version *int   `json:"version"`
		Rule    string `json:"rule"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&in) != nil || in.Version == nil {
		failPaper(c, 400, "版本缺失")
		return
	}
	db := p.s.store.DB()
	var raw string
	var r experiment
	if db.QueryRow(`SELECT state FROM paper_runs WHERE owner=? AND id=?`, uid, id).Scan(&raw) != nil {
		failPaper(c, 404, "实验不存在")
		return
	}
	if json.Unmarshal([]byte(raw), &r) != nil || r.Version != *in.Version || r.Engine != dailyVersion || r.Model != "" || r.Remaining != 0 || r.Stopped {
		failPaper(c, 409, "需已完成的新版规则回放或有效跟踪，请刷新")
		return
	}
	if strings.HasSuffix(c.FullPath(), "/stop") {
		if !r.Follow {
			failPaper(c, 400, "不是跟踪账户")
			return
		}
		r.Stopped = true
		r.Version++
		state, _ := json.Marshal(r)
		res, e := db.Exec(`UPDATE paper_runs SET state=?,version=? WHERE owner=? AND id=? AND version=?`, string(state), r.Version, uid, id, *in.Version)
		if e != nil {
			failPaper(c, 500, "未保存")
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			failPaper(c, 409, "已更新，请刷新")
			return
		}
		c.JSON(200, r)
		return
	}
	if r.Follow || (in.Rule != "ma200" && in.Rule != "momentum") {
		failPaper(c, 400, "只支持历史规则实验")
		return
	}
	now := time.Now().UTC()
	base := paper.New("hold")
	base.BuyOnce = true
	child := experiment{ID: uuid.NewString(), Parent: id, Rule: in.Rule, Engine: dailyVersion, Follow: true, Day: now.Format(dayLayout), Start: now.AddDate(0, 0, 1).Format(dayLayout), experimentConfig: r.experimentConfig, Accounts: []paper.Account{base, paper.New(in.Rule)}}
	child.Name = r.Name + " · " + in.Rule + " 跟踪"
	child.Days = 0
	state, _ := json.Marshal(child)
	res, e := db.Exec(`INSERT INTO paper_runs(id,owner,version,state,bars) SELECT ?,?,0,?,'[]' WHERE NOT EXISTS (SELECT 1 FROM paper_runs WHERE owner=? AND json_extract(state,'$.parent')=? AND json_extract(state,'$.rule')=? AND json_extract(state,'$.stopped')=0)`, child.ID, uid, string(state), uid, id, in.Rule)
	if e != nil {
		failPaper(c, 500, "跟踪创建失败")
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		failPaper(c, 409, "此回放已有相同规则在跟踪，请刷新")
		return
	}
	c.JSON(200, child)
}

func (p *paperService) loop() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		if err := p.checkDaily(time.Now().UTC()); err != nil {
			log.Printf("paper daily: %v", err)
		}
		<-ticker.C
	}
}

// Read and close rows before fetching quotes: SQLite can have a single connection.
func (p *paperService) checkDaily(now time.Time) error {
	db := p.s.store.DB()
	if _, err := db.Exec(paperSchema); err != nil {
		return err
	}
	rows, e := db.Query(`SELECT id FROM paper_runs WHERE json_extract(state,'$.follow')=1 AND json_extract(state,'$.stopped')=0`)
	if e != nil {
		return e
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var result error
	for _, id := range ids {
		if err := p.settle(id, now.UTC()); err != nil {
			result = err
		}
	}
	return result
}

func (p *paperService) settle(id string, now time.Time) error {
	db := p.s.store.DB()
	var raw, data string
	var r experiment
	if e := db.QueryRow(`SELECT state,bars FROM paper_runs WHERE id=?`, id).Scan(&raw, &data); e != nil {
		return e
	}
	if e := json.Unmarshal([]byte(raw), &r); e != nil {
		return e
	}
	if !r.Follow || r.Stopped {
		return nil
	}
	v := r.Version
	r.Checked = now.Format(time.RFC3339)
	r.Warning = ""
	last, err := time.Parse(dayLayout, r.Day)
	if err != nil {
		return err
	}
	due := int(now.Truncate(24*time.Hour).Sub(last)/(24*time.Hour)) - 1
	if due > 0 {
		next, e := p.advanceDaily(&r, data, due, now)
		if e != nil {
			// Discard even partially computed points on any error.
			var original experiment
			if err := json.Unmarshal([]byte(raw), &original); err != nil {
				return err
			}
			original.Checked = r.Checked
			original.Warning = e.Error()
			r = original
		} else {
			data = next
			r.Version++
		}
	}
	state, err := json.Marshal(r)
	if err != nil {
		return err
	}
	// A concurrent stop or another settlement wins. No network call holds a DB lock.
	_, err = db.Exec(`UPDATE paper_runs SET state=?,bars=?,version=? WHERE id=? AND version=?`, string(state), data, r.Version, id, v)
	return err
}

func (p *paperService) advanceDaily(r *experiment, data string, due int, now time.Time) (string, error) {
	if r.Engine != dailyVersion || len(r.Accounts) != 2 || r.Accounts[0].Mode != "hold" || !r.Accounts[0].BuyOnce || r.Accounts[1].Mode != r.Rule || (r.Rule != "ma200" && r.Rule != "momentum") || r.Model != "" || due > 1095 {
		return "", errors.New("规则版本不兼容或缺口超过1095天，请重新创建跟踪")
	}
	n := 201
	if due > 1 {
		n = 565
	}
	if due > 365 {
		n = 1295
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	bars, err := p.candles(ctx, r.Symbol, n)
	if err != nil || len(bars) != n || bars[n-1].Day != now.AddDate(0, 0, -1).Format(dayLayout) || bars[n-due-1].Day != r.Day {
		return "", errors.New("闭合行情缺失，未记账，稍后自动重试")
	}
	var saved []paper.Bar
	if json.Unmarshal([]byte(data), &saved) != nil {
		return "", errors.New("行情快照损坏")
	}
	if len(saved) == 0 {
		saved = bars[n-due-200 : n-due : n-due]
	} else if len(saved) < 200 || saved[len(saved)-1].Day != r.Day {
		return "", errors.New("行情与账本不同步")
	}
	for _, bar := range bars[n-due:] {
		prev, e := time.Parse(dayLayout, r.Day)
		if e != nil || bar.Day != prev.AddDate(0, 0, 1).Format(dayLayout) {
			return "", errors.New("行情不连续，稍后重试")
		}
		saved = append(saved, bar)
		for k := range r.Accounts {
			if e := paper.Step(&r.Accounts[k], saved, len(saved)-1, r.Cap, r.Fee, r.Slip, 0, 0, ""); e != nil {
				return "", e
			}
		}
		r.Day = bar.Day
		r.Days++
	}
	out, e := json.Marshal(saved)
	return string(out), e
}
