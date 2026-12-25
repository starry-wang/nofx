package api

import (
	"encoding/json"
	"net/http/httptest"
	"nofx/store"
	"testing"
)

func TestResearchOnly(t *testing.T) {
	t.Setenv("STARRY_RESEARCH_ONLY", "0")
	if ResearchOnly() {
		t.Fatal("explicit 0")
	}
	t.Setenv("STARRY_RESEARCH_ONLY", "typo")
	if !ResearchOnly() {
		t.Fatal("invalid mode must not expose live routes")
	}
	t.Setenv("STARRY_RESEARCH_ONLY", "1")
	st, err := store.New(t.TempDir() + "/research.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewServer(nil, st, nil, nil, 8080)
	if !s.researchOnly || s.traderManager != nil || s.debateHandler != nil {
		t.Fatal("live dependencies present")
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/config", 200}, {"GET", "/health", 200}, {"GET", "/paper", 401}, {"GET", "/models", 401},
		{"GET", "/exchanges", 404}, {"POST", "/traders", 404}, {"POST", "/traders/abc/start", 404},
		{"POST", "/traders/abc/close-position", 404}, {"POST", "/debates/foo/execute", 404},
		{"GET", "/account", 404}, {"POST", "/extensions/call", 404}, {"POST", "/strategies/test-run", 404},
	} {
		w := httptest.NewRecorder()
		s.router.ServeHTTP(w, httptest.NewRequest(tc.method, "/api"+tc.path, nil))
		if w.Code != tc.status {
			t.Errorf("%s %s: %v", tc.method, tc.path, w.Code)
		}
		if tc.path == "/config" {
			var cfg struct {
				ResearchOnly bool `json:"research_only"`
			}
			if json.Unmarshal(w.Body.Bytes(), &cfg) != nil || !cfg.ResearchOnly {
				t.Fatal("mode not published")
			}
		}
	}
}
