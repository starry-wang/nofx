package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"nofx/config"
	"nofx/crypto"
	"nofx/mcp"
	"nofx/store"
)

type directProbe struct {
	mcp.AIClient
	n                   int
	secret, base, model string
	fail                bool
}

func (p *directProbe) SetAPIKey(k, u, m string) { p.secret, p.base, p.model = k, u, m }
func (p *directProbe) CallWithContext(ctx context.Context, s, u string) (string, error) {
	p.n++
	if p.fail {
		return "", errors.New("fixture-secret")
	}
	return "fixture-secret", nil
}
func TestDirectModelConfiguration(t *testing.T) {
	st, err := store.New(t.TempDir() + "/models.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if config.Get() == nil {
		t.Setenv("JWT_SECRET", strings.Repeat("local-test-fixture", 4))
		config.Init()
	}
	cfg := config.Get()
	original := cfg.TransportEncryption
	cfg.TransportEncryption = false
	defer func() { cfg.TransportEncryption = original }()
	s := &Server{store: st, researchOnly: true}
	p := &directProbe{}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", c.GetHeader("Account")) })
	r.PUT("/models", s.handleUpdateModelConfigs)
	r.GET("/models", s.handleGetModelConfigs)
	r.GET("/supported", s.handleGetSupportedModels)
	r.POST("/models/:id/test", func(c *gin.Context) {
		s.testDirectWith(c, func(id string, _ ...mcp.ClientOption) mcp.AIClient {
			if id != "directchat" {
				t.Fatal("unexpected provider")
			}
			return p
		})
	})
	send := func(uid, method, path string, payload any, status int) string {
		t.Helper()
		b, _ := json.Marshal(payload)
		q := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		q.Header.Set("Account", uid)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != status || strings.Contains(w.Body.String(), "fixture-secret") {
			t.Fatalf("status=%d, expected %d, check redaction", w.Code, status)
		}
		return w.Body.String()
	}
	var templates []ModelConfig
	if err := json.Unmarshal([]byte(send("a", "GET", "/supported", nil, 200)), &templates); err != nil || len(templates) < 4 || templates[0].Provider != "directchat" || templates[1].Provider != "directresponses" || templates[2].Provider != "directanthropic" {
		t.Fatal("protocol order")
	}
	const base = "https://1.1.1.1/v1" // URL validation only; the probe is an injected offline double.
	if st.AIModel().UpdateWithName("a", "directchat", "owner", true, "fixture-secret", base, "test-model") == nil {
		t.Fatal("plaintext storage")
	}
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(crypto.EnvRSAPrivateKey, string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})))
	t.Setenv(crypto.EnvDataEncryptionKey, "direct-config-test-fixture")
	service, err := crypto.NewCryptoService()
	if err != nil {
		t.Fatal(err)
	}
	crypto.SetGlobalCryptoService(service)
	defer crypto.SetGlobalCryptoService(nil)
	save := func(uid, id, key, url string, status int) {
		t.Helper()
		send(uid, "PUT", "/models", UpdateModelConfigRequest{Models: map[string]ModelConfigUpdate{id: {Name: "owner", Enabled: true, APIKey: key, CustomAPIURL: url, CustomModelName: "test-model"}}}, status)
	}
	t.Setenv("STARRY_MODEL_BASE", "https://gateway.example.org/custom/v1")
	t.Setenv("STARRY_MODEL_LAN_IP", "10.20.30.40")
	save("gateway-test", "directresponses", "fixture-secret", "https://gateway.example.org/custom/v1", 200)
	for _, bad := range []string{"http://1.1.1.1/v1", "https://localhost/v1", base + "?key=x", base + "/messages", base + "/responses", base + "/chat/completions", "https://user@1.1.1.1/v1"} {
		save("a", "directchat", "fixture-secret", bad, 400)
	}
	for _, kind := range []string{"directchat", "directchat", "directresponses", "directanthropic"} {
		save("a", kind, "fixture-secret", base+"/", 200)
	}
	var rows []SafeModelConfig
	err = json.Unmarshal([]byte(send("a", "GET", "/models", nil, 200)), &rows)
	if err != nil || len(rows) != 4 {
		t.Fatal("instances")
	}
	var id string
	for _, m := range rows {
		if m.Provider == "directchat" {
			id = m.ID
		}
		if !m.HasAPIKey || m.Name != "owner" {
			t.Fatal("metadata")
		}
	}
	var stored string
	if err := st.DB().QueryRow("select api_key from ai_models where id=?", id).Scan(&stored); err != nil || !service.IsEncryptedStorageValue(stored) {
		t.Fatal("not encrypted")
	}
	save("b", id, "fixture-secret", base, 400)
	save("a", id, "", base+"/new", 400)
	save("a", id, "", base, 200)
	path := "/models/" + id + "/test"
	send("b", "POST", path, nil, 404)
	send("a", "POST", path, nil, 200)
	if p.n != 1 || p.secret != "fixture-secret" || p.base != base || p.model != "test-model" {
		t.Fatal("probe routing")
	}
	p.fail = true
	send("a", "POST", path, nil, 502)
	if p.n != 2 {
		t.Fatal("unexpected retry")
	}
	if err := st.AIModel().Create("a", "wallet", "wallet", "claw402", true, "not-a-real-key", ""); err != nil {
		t.Fatal(err)
	}
	if v, e := st.AIModel().ResolveClaw402WalletKey("a", id); e != nil || v != "" {
		t.Fatal("unexpected wallet")
	}
}
