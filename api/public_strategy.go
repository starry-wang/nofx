package api

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"nofx/store"
	"strings"
)

func (s *Server) registerPublicStrategy(g *gin.RouterGroup) {
	g.GET("/public-strategy", s.publicStrategy)
	g.POST("/public-strategy", s.publicStrategy)
}

func (s *Server) publicStrategy(c *gin.Context) {
	uid := c.GetString("user_id")
	if uid == "" {
		c.JSON(401, gin.H{"error": "请登录"})
		return
	}
	db := s.store.Strategy()
	if c.Request.Method == http.MethodGet {
		rows, err := db.List(uid)
		if err != nil {
			c.JSON(500, gin.H{"error": "读取策略失败"})
			return
		}
		legacy := []gin.H{}
		for _, row := range rows {
			if row.UserID == uid {
				if cfg, e := row.ParseConfig(); e == nil && cfg.CoinSource.SourceType == "coinpool" {
					legacy = append(legacy, gin.H{"id": row.ID, "name": row.Name})
				}
			}
		}
		c.JSON(200, gin.H{"legacy": legacy})
		return
	}
	var req struct {
		Venue    string `json:"venue"`
		LegacyID string `json:"legacyId"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	if c.ShouldBindJSON(&req) != nil || (req.Venue != "okx" && req.Venue != "binance") {
		c.JSON(400, gin.H{"error": "仅支持 okx 或 binance"})
		return
	}
	desc := "使用 BTC/ETH 公开合约快照辅助实时分析；非执行报价，不代表原 AI500、资金净流或持仓胜率。"
	if req.LegacyID != "" {
		old, err := db.Get(uid, req.LegacyID)
		if err != nil || old.UserID != uid {
			c.JSON(404, gin.H{"error": "未找到旧策略"})
			return
		}
		prev, e := old.ParseConfig()
		if e != nil || prev.CoinSource.SourceType != "coinpool" {
			c.JSON(400, gin.H{"error": "只有旧版 CoinPool 可引用"})
			return
		}
		desc += " 仅引用旧策略 ID：" + old.ID + "；不复制其选币、风险或工具配置。"
	}
	cfg := store.GetDefaultStrategyConfig("zh")
	cfg.PublicVenue = req.Venue
	cfg.StrategyType = "ai_trading"
	cfg.CoinSource = store.CoinSourceConfig{SourceType: "static", StaticCoins: []string{"BTCUSDT", "ETHUSDT"}}
	cfg.RiskControl = store.RiskControlConfig{MaxPositions: 1, BTCETHMaxLeverage: 1, AltcoinMaxLeverage: 1, BTCETHMaxPositionValueRatio: 0.1, AltcoinMaxPositionValueRatio: 0.1, MaxMarginUsage: 0.1, MinPositionSize: 12, MinRiskRewardRatio: 3, MinConfidence: 80}
	cfg.PromptSections = store.PromptSectionsConfig{RoleDefinition: "BTC/ETH 公开行情研究员。仅分析这两个标的，不依赖外部选币榜。", TradingFrequency: "避免频繁调仓。", EntryStandards: "公开衍生品快照仅作参考；主动成交差不是链上资金流。数据缺失、过时或矛盾时等待，不开新仓。", DecisionProcess: "核对来源、单位、时间与成本，遵守风险限制和规定输出格式。"}
	row := &store.Strategy{ID: uuid.NewString(), UserID: uid, Name: "公开行情 · " + strings.ToUpper(req.Venue) + " BTC/ETH", Description: desc}
	if row.SetConfig(&cfg) != nil || db.CreateExact(row) != nil {
		c.JSON(500, gin.H{"error": "创建失败"})
		return
	}
	c.JSON(200, gin.H{"id": row.ID, "name": row.Name})
}
