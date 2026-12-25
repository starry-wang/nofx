package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"nofx/paper"
	"nofx/store"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDailyRecovery(t *testing.T) {
	file := t.TempDir() + "/db"
	st, e := store.New(file)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { st.DB().Close() }()
	if _, e = st.DB().Exec(paperSchema); e != nil {
		t.Fatal(e)
	}
	parent := experiment{ID: "source", Engine: dailyVersion, experimentConfig: experimentConfig{Name: "sample", Symbol: "BTC-USDT", Cap: .6, Fee: 10, Slip: 5}}
	state, _ := json.Marshal(parent)
	if _, e = st.DB().Exec(`INSERT INTO paper_runs VALUES('source','a',0,?,'[]')`, string(state)); e != nil {
		t.Fatal(e)
	}
	p := &paperService{s: &Server{store: st}}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("Account")) })
	r.POST("/:id/follow", p.follow)
	r.POST("/:id/stop", p.follow)
	r.POST("/:id/step", p.handle)
	send := func(u, path, in string, status int) experiment {
		t.Helper()
		w := httptest.NewRecorder()
		q := httptest.NewRequest("POST", path, strings.NewReader(in))
		q.Header.Set("Account", u)
		r.ServeHTTP(w, q)
		if w.Code != status {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		var out experiment
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal("json")
		}
		return out
	}
	const in = `{"rule":"ma200","version":0}`
	send("b", "/source/follow", in, 404)
	x := send("a", "/source/follow", in, 200)
	send("a", "/source/follow", in, 409)
	send("a", "/"+x.ID+"/step", `{"version":0,"steps":1}`, 409)
	now := time.Now().UTC().Truncate(24 * time.Hour)
	if x.Start != now.AddDate(0, 0, 1).Format(dayLayout) || x.Accounts[0].Nav != 10000 {
		t.Fatal("start")
	}
	// Simulate starting four days earlier; actual closed candles can be used without waiting.
	x.Day = now.AddDate(0, 0, -4).Format(dayLayout)
	x.Start = now.AddDate(0, 0, -3).Format(dayLayout)
	raw, _ := json.Marshal(x)
	if _, e := st.DB().Exec(`UPDATE paper_runs SET state=? WHERE id=?`, string(raw), x.ID); e != nil {
		t.Fatal(e)
	}
	check := func(tm time.Time) experiment {
		t.Helper()
		if e := p.checkDaily(tm); e != nil {
			t.Fatal(e)
		}
		var v string
		var out experiment
		if st.DB().QueryRow(`SELECT state FROM paper_runs WHERE id=?`, x.ID).Scan(&v) != nil || json.Unmarshal([]byte(v), &out) != nil {
			t.Fatal("read")
		}
		return out
	}
	p.candles = func(context.Context, string, int) ([]paper.Bar, error) { return nil, errors.New("offline") }
	if y := check(now); y.Warning == "" || y.Days != 0 {
		t.Fatal("gap")
	}
	var all []paper.Bar
	for i := 565; i >= 1; i-- {
		all = append(all, paper.Bar{Day: now.AddDate(0, 0, -i).Format(dayLayout), Open: 1000 - float64(i), Close: 1001 - float64(i)})
	}
	if os.Getenv("CHECK_OKX") == "1" {
		all, e = historyBars(context.Background(), "BTC-USDT", 565)
		if e != nil {
			t.Fatal(e)
		}
	}
	p.candles = func(context.Context, string, int) ([]paper.Bar, error) { return all[362:563], nil }
	if y := check(now.AddDate(0, 0, -2)); y.Days != 1 {
		t.Fatalf("first day: %s", y.Warning)
	}
	if e := st.DB().Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := store.New(file)
	if e != nil {
		t.Fatal(e)
	}
	st = reopened
	p.s.store = st
	p.candles = func(context.Context, string, int) ([]paper.Bar, error) { return all, nil }
	y := check(now)
	z := check(now)
	if y.Version != 2 || z.Version != 2 || z.Days != 3 || z.Warning != "" || len(z.Accounts[1].History) != 3 {
		t.Fatalf("recovery %+v", z)
	}
	for _, a := range z.Accounts {
		once := paper.New(a.Mode)
		once.BuyOnce = a.Mode == "hold"
		for i := 562; i < 565; i++ {
			if e := paper.Step(&once, all, i, .6, 10, 5, 0, 0, ""); e != nil {
				t.Fatal(e)
			}
		}
		if once.Nav != a.Nav || a.Mode == "hold" && (a.History[1].Trade != 0 || a.History[2].Trade != 0) {
			t.Fatal("divergence")
		}
		t.Log(a.Mode, a.Nav)
	}
	path := "/" + x.ID + "/stop"
	send("b", path, `{"version":2}`, 404)
	send("a", path, `{"version":1}`, 409)
	send("a", path, `{"version":2}`, 200)
	if y := check(now.AddDate(0, 0, 2)); !y.Stopped || y.Days != 3 || y.Warning != "" {
		t.Fatal("stop")
	}
}
