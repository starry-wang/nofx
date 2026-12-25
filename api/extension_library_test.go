package api

import (
	"database/sql"
	"encoding/json"
	"github.com/gin-gonic/gin"
	_ "modernc.org/sqlite"
	"net/http/httptest"
	"nofx/store"
	"strings"
	"testing"
)

func TestExtensionLibrary(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	s := Server{store: store.NewFromDB(db)}
	r := gin.New()
	g := r.Group("/api")
	g.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("Account")) })
	s.registerExtensionLibrary(g)
	const base = "/api/extensions/templates"
	send := func(user, verb, suffix, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(verb, base+suffix, strings.NewReader(body))
		req.Header.Set("Account", user)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("expected %d got %d %s", status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const body = `{"name":"my skill","config":{"enabled":true,"mode":"auto","skill":"hello","files":{"references/a.md":"sample"},"allowed_tools":["oracle_snapshot"],"endpoint":"https://oracle.komako.me/mcp"}}`
	send("", "GET", "", "", 401)
	send("alice", "POST", "", `{"name":"missing","config":{}}`, 400)
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(send("alice", "POST", "", body, 201)), &created); err != nil || created.ID == "" {
		t.Fatal("missing ID")
	}
	send("alice", "POST", "", body, 409)
	if got := send("bob", "GET", "", "", 200); got != `{"templates":[]}` {
		t.Fatal(got)
	}
	send("bob", "POST", "", body, 201)
	suffix := "/" + created.ID
	send("bob", "GET", suffix, "", 404)
	send("bob", "DELETE", suffix, "", 404)
	got := send("alice", "GET", suffix, "", 200)
	if !strings.Contains(got, `"enabled":false`) || !strings.Contains(got, "sample") || !strings.Contains(got, "oracle_snapshot") {
		t.Fatal(got)
	}
	send("alice", "DELETE", suffix, "", 200)
	send("alice", "GET", suffix, "", 404)
}
