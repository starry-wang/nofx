package api

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"nofx/mcp"
	"nofx/security"
	"nofx/store"
)

func validDirectURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return false
	}
	path := strings.TrimRight(u.Path, "/")
	for _, suffix := range []string{"/chat/completions", "/responses", "/messages"} {
		if strings.HasSuffix(path, suffix) {
			return false
		}
	}
	return security.ModelGateway(raw) != nil || security.ValidateURL(raw) == nil
}

// One explicit probe, using only a saved instance owned by this account.
// Never use a fallback client or echo provider responses (including errors).
func (s *Server) handleDirectTest(c *gin.Context) {
	s.testDirectWith(c, mcp.NewAIClientByProvider)
}

func (s *Server) testDirectWith(c *gin.Context, factory func(string, ...mcp.ClientOption) mcp.AIClient) {
	uid := c.GetString("user_id")
	if uid == "" {
		c.JSON(401, gin.H{"error": "请登录"})
		return
	}
	m, err := s.store.AIModel().Get(uid, c.Param("id"))
	if err != nil || m.UserID != uid || !store.IsDirectProvider(m.Provider) {
		c.JSON(404, gin.H{"error": "未找到此自有模型"})
		return
	}
	if m.APIKey == "" || m.CustomModelName == "" || !validDirectURL(m.CustomAPIURL) {
		c.JSON(400, gin.H{"error": "请检查模型配置"})
		return
	}
	client := factory(m.Provider)
	caller, ok := client.(interface {
		CallWithContext(context.Context, string, string) (string, error)
	})
	if !ok {
		c.JSON(503, gin.H{"error": "模型适配器不可用"})
		return
	}
	client.SetAPIKey(string(m.APIKey), m.CustomAPIURL, m.CustomModelName)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	text, err := caller.CallWithContext(ctx, "Return only the word OK.", "Connection test.")
	if err != nil || strings.TrimSpace(text) == "" {
		c.JSON(502, gin.H{"error": "未收到有效回复，请核对协议、地址、模型名与密钥。供应商可能已计费。"})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
