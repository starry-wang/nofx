package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"nofx/provider/publicdata"
	"nofx/store"
	"os"
	"strings"
	"testing"
)

type studyFixture struct{ inputs []string }

func (f *studyFixture) CallWithContext(_ context.Context, _, s string) (string, error) {
	f.inputs = append(f.inputs, s)
	return "analysis", nil
}
func TestStudyPair(t *testing.T) {
	r := publicStudy{Snapshot: json.RawMessage(`{"symbol":"BTCUSDT"}`), Oracle: "context"}
	f := &studyFixture{}
	if runStudy(context.Background(), f, &r) != nil || len(f.inputs) != 2 || f.inputs[0] != string(r.Snapshot) || !strings.HasPrefix(f.inputs[1], f.inputs[0]) || !strings.HasSuffix(f.inputs[1], r.Oracle) {
		t.Fatal("pair")
	}
}
func TestStudyLedger(t *testing.T) {
	st, e := store.New(t.TempDir() + "/study.db")
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	p := &studyService{s: &Server{store: st}, oracle: func(context.Context) (string, error) { return "BTC", nil }, snapshot: func(context.Context, string, string) (publicdata.Report, error) {
		return publicdata.Report{Symbol: "ETHUSDT", Venue: "okx"}, nil
	}}
	if os.Getenv("CHECK_STUDY") == "1" {
		p.snapshot = publicdata.Snapshot
		p.oracle = oracleSnapshot
	}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("User")) })
	r.GET("/", p.study)
	r.POST("/", p.study)
	send := func(u, body string, want int) string {
		t.Helper()
		verb := "GET"
		if body != "" {
			verb = "POST"
		}
		q := httptest.NewRequest(verb, "/", strings.NewReader(body))
		q.Header.Set("User", u)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	in := `{"symbol":"ETHUSDT","venue":"okx","oracle":true}`
	send("a", `{"model":"x"}`, 400)
	send("a", in, 200)
	p.oracle = func(context.Context) (string, error) { return "", errors.New("offline") }
	send("a", in, 502)
	var rows []struct {
		Snapshot publicdata.Report
		Oracle   string
	}
	if json.Unmarshal([]byte(send("a", "", 200)), &rows) != nil || len(rows) != 1 || rows[0].Snapshot.Symbol != "ETHUSDT" || rows[0].Oracle == "" || send("b", "", 200) != "[]" {
		t.Fatal("isolation")
	}
}
