package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"nofx/paper"
	"nofx/store"
	"os"
	"strings"
	"testing"
)

func TestPaperAPI(t *testing.T) {
	st, e := store.New(t.TempDir() + "/test.db")
	if e != nil {
		t.Fatal(e)
	}
	defer st.DB().Close()
	p := paperService{s: &Server{store: st}, candles: func(context.Context, string, int) ([]paper.Bar, error) {
		b := []paper.Bar{}
		for i := 1; i <= 565; i++ {
			b = append(b, paper.Bar{Day: fmt.Sprintf("%04d", i), Open: float64(i), Close: float64(i)})
		}
		return b, nil
	}}
	if os.Getenv("CHECK_OKX") == "1" {
		p.candles = historyBars
	}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("Account")) })
	r.POST("/paper", p.handle)
	r.POST("/paper/:id/step", p.handle)
	r.GET("/paper", p.handle)
	send := func(u, path, body string, status int) string {
		t.Helper()
		verb := "POST"
		if body == "" {
			verb = "GET"
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(verb, "/paper"+path, strings.NewReader(body))
		req.Header.Set("Account", u)
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	var a experiment
	raw := send("a", "", `{"name":"baseline","symbol":"BTC-USDT","cap":1,"fee":10,"slip":5}`, 200)
	if json.Unmarshal([]byte(raw), &a) != nil || len(a.Accounts) != 3 {
		t.Fatal(raw)
	}
	path := "/" + a.ID + "/step"
	in := `{"steps":20,"version":0}`
	send("b", path, in, 404)
	send("a", path, in, 200)
	send("a", path, in, 409)
	if strings.Contains(send("b", "", "", 200), a.ID) || !strings.Contains(send("a", "", "", 200), a.ID) {
		t.Fatal("isolation")
	}
	for v := 1; v <= 1; v++ {
		if json.Unmarshal([]byte(send("a", path, fmt.Sprintf(`{"steps":1095,"version":%d}`, v), 200)), &a) != nil {
			t.Fatal("decode")
		}
	}
	if a.Remaining != 0 || len(a.Accounts[0].History) != 365 {
		t.Fatal("incomplete")
	}
	for _, ac := range a.Accounts {
		t.Logf("%s %s %s %.2f", ac.History[0].Day, a.Day, ac.Mode, ac.Nav)
	}
}
