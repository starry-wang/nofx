package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"nofx/store"
)

// Templates are private snapshots, never links to running strategies. Loading a
// template requires reviewing and explicitly enabling its tools again.
func (s *Server) registerExtensionLibrary(protected *gin.RouterGroup) {
	g := protected.Group("/extensions/templates")
	g.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if c.GetString("user_id") == "" {
			c.AbortWithStatusJSON(401, gin.H{"error": "请先登录"})
			return
		}
		if _, err := s.store.DB().ExecContext(c.Request.Context(), `CREATE TABLE IF NOT EXISTS extension_templates (
    id TEXT PRIMARY KEY, user_id TEXT NOT NULL, name TEXT NOT NULL,
    config TEXT NOT NULL, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(user_id,name))`); err != nil {
			c.AbortWithStatusJSON(500, gin.H{"error": "模板库暂不可用"})
			return
		}
		c.Next()
	})
	g.GET("", s.listExtensionTemplates)
	g.POST("", s.saveExtensionTemplate)
	g.GET("/:id", s.getExtensionTemplate)
	g.DELETE("/:id", s.removeExtensionTemplate)
}

func (s *Server) listExtensionTemplates(c *gin.Context) {
	rows, err := s.store.DB().QueryContext(c.Request.Context(), `SELECT id,name FROM extension_templates WHERE user_id=? ORDER BY created_at DESC,name`, c.GetString("user_id"))
	if err != nil {
		c.JSON(500, gin.H{"error": "读取模板库失败"})
		return
	}
	defer rows.Close()
	list := []gin.H{}
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) != nil {
			c.JSON(500, gin.H{"error": "读取模板失败"})
			return
		}
		list = append(list, gin.H{"id": id, "name": name})
	}
	if rows.Err() != nil {
		c.JSON(500, gin.H{"error": "读取模板库失败"})
		return
	}
	c.JSON(200, gin.H{"templates": list})
}

func validateTemplate(x *store.StrategyExtensions) error {
	if x == nil {
		return errors.New("缺少扩展配置")
	}
	if x.Endpoint != "" && x.Endpoint != "http://127.0.0.1:8010/mcp" {
		u, err := url.Parse(x.Endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(x.Endpoint, "?#") {
			return errors.New("请使用不含凭据的 HTTPS 地址或本机 Digital Oracle")
		}
	}
	if x.Mode == "auto" && x.Endpoint != "" && len(x.AllowedTools) == 0 {
		return errors.New("请选择可调用工具")
	}
	x.Enabled = true
	err := x.Validate()
	x.Enabled = false
	return err
}

func (s *Server) saveExtensionTemplate(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var req struct {
		Name   string                    `json:"name"`
		Config *store.StrategyExtensions `json:"config"`
	}
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(400, gin.H{"error": "模板请求格式或大小不正确"})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || utf8.RuneCountInString(req.Name) > 60 || strings.IndexFunc(req.Name, unicode.IsControl) >= 0 {
		c.JSON(400, gin.H{"error": "模板名称应为 1–60 个字符"})
		return
	}
	if err := validateTemplate(req.Config); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	data, err := json.Marshal(req.Config)
	if err != nil {
		c.JSON(400, gin.H{"error": "配置格式错误"})
		return
	}
	id := uuid.NewString()
	res, err := s.store.DB().ExecContext(c.Request.Context(), `INSERT INTO extension_templates(id,user_id,name,config) VALUES(?,?,?,?) ON CONFLICT(user_id,name) DO NOTHING`, id, c.GetString("user_id"), req.Name, string(data))
	if err != nil {
		c.JSON(500, gin.H{"error": "保存模板失败"})
		return
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		c.JSON(409, gin.H{"error": "模板名称已存在，请更换名称"})
		return
	}
	c.JSON(201, gin.H{"id": id, "name": req.Name})
}

func (s *Server) getExtensionTemplate(c *gin.Context) {
	var data string
	err := s.store.DB().QueryRowContext(c.Request.Context(), `SELECT config FROM extension_templates WHERE user_id=? AND id=?`, c.GetString("user_id"), c.Param("id")).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(404, gin.H{"error": "模板不存在"})
		return
	}
	var x store.StrategyExtensions
	if err != nil || json.Unmarshal([]byte(data), &x) != nil || validateTemplate(&x) != nil {
		c.JSON(500, gin.H{"error": "无法载入模板"})
		return
	}
	c.JSON(200, gin.H{"config": x})
}
func (s *Server) removeExtensionTemplate(c *gin.Context) {
	res, err := s.store.DB().ExecContext(c.Request.Context(), `DELETE FROM extension_templates WHERE user_id=? AND id=?`, c.GetString("user_id"), c.Param("id"))
	if err != nil {
		c.JSON(500, gin.H{"error": "删除失败"})
		return
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		c.JSON(404, gin.H{"error": "模板不存在"})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
