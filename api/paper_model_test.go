package api

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"nofx/mcp"
	"nofx/paper"
	"nofx/store"
	"testing"
)

func TestPaperModel(t *testing.T) {
	st, e := store.New(t.TempDir() + "/mock.db")
	if e != nil {
		t.Fatal(e)
	}
	defer st.DB().Close()
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"{\"target\":0.4,\"reason\":\"demo\"}"}}]}`)
	}))
	defer m.Close()
	mcp.RegisterProvider("paper-fixture", func(...mcp.ClientOption) mcp.AIClient {
		return mcp.NewClient(mcp.WithHTTPClient(m.Client()))
	})
	_, e = st.DB().Exec(`INSERT INTO ai_models(id,user_id,name,provider,enabled,api_key,custom_api_url,custom_model_name) VALUES('mock','alice','demo','paper-fixture',1,'fixture',?,'demo')`, m.URL)
	if e != nil {
		t.Fatal(e)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	p := paperService{s: &Server{store: st}}
	x, r, e := p.advice(c, "alice", experiment{experimentConfig: experimentConfig{Model: "mock", Symbol: "BTC-USDT"}}, make([]paper.Bar, 200))
	if e != nil || x != .4 || r != "demo" {
		t.Fatal(e, x, r)
	}
}
