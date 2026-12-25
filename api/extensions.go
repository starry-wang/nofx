package api

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"nofx/store"
	"nofx/toolbridge"
)

func extensionTools(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var x store.StrategyExtensions
	if c.ShouldBindJSON(&x) != nil || x.Endpoint == "" || len(x.Endpoint) > 2048 {
		c.JSON(400, gin.H{"error": "请检查 MCP 地址和参数"})
		return
	}
	ctx := c.Request.Context()
	if c.FullPath() == "/api/extensions/list" {
		tools, err := toolbridge.List(ctx, x.Endpoint)
		if err != nil {
			c.JSON(502, gin.H{"error": "发现工具失败，请检查服务地址、网络和协议"})
			return
		}
		c.JSON(200, gin.H{"tools": tools})
		return
	}
	x.Enabled = true
	if err := x.Validate(); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	text, err := toolbridge.Call(ctx, x.Endpoint, x.Tool, x.Arguments)
	if err != nil {
		c.JSON(502, gin.H{"error": "调用失败，请核对工具、参数和服务状态"})
		return
	}
	c.JSON(200, gin.H{"result": text})
}
