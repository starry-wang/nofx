package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"nofx/store"
	"strings"
	"testing"
)

func TestPublicStrategyCopy(t *testing.T) {
	st, err := store.New(t.TempDir() + "/s.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const old = `{"coin_source":{"source_type":"coinpool"},"custom_prompt":"do-not-copy"}`
	if e := st.Strategy().CreateExact(&store.Strategy{ID: "old", UserID: "a", Name: "before", IsActive: true, Config: old}); e != nil {
		t.Fatal(e)
	}
	s := Server{store: st}
	r := gin.New()
	g := r.Group("/api")
	g.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("user")) })
	s.registerPublicStrategy(g)
	call := func(user, payload string, status int) string {
		t.Helper()
		verb := "POST"
		if payload == "" {
			verb = "GET"
		}
		q := httptest.NewRequest(verb, "/api/public-strategy", strings.NewReader(payload))
		q.Header.Set("user", user)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("", "", 401)
	if strings.Contains(call("b", "", 200), "old") || !strings.Contains(call("a", "", 200), "before") {
		t.Fatal("list")
	}
	const req = `{"venue":"okx","legacyId":"old"}`
	call("b", req, 404)
	call("a", `{"venue":"bad"}`, 400)
	var created struct{ ID string }
	if json.Unmarshal([]byte(call("a", req, 200)), &created) != nil {
		t.Fatal("response")
	}
	x, e := st.Strategy().Get("a", created.ID)
	if e != nil || x.IsPublic || x.IsActive || x.ConfigVisible || strings.Contains(x.Config, "do-not-copy") {
		t.Fatal("unsafe copy")
	}
	cfg, e := x.ParseConfig()
	if e != nil || cfg.PublicVenue != "okx" || cfg.CoinSource.SourceType != "static" || cfg.RiskControl.BTCETHMaxLeverage != 1 {
		t.Fatal("public config")
	}
	src, e := st.Strategy().Get("a", "old")
	if e != nil || src.Config != old || !src.IsActive {
		t.Fatal("edited source")
	}
}
