package api

import "os"

// ResearchOnly preserves the original upstream mode when unset. A malformed
// explicit setting must never silently re-enable live trading.
func ResearchOnly() bool {
	value, set := os.LookupEnv("STARRY_RESEARCH_ONLY")
	return set && value != "0"
}

// This is an allowlist, not a filter over the upstream trading API. Do not
// register any handler that can load traders or read exchange configurations.
func (s *Server) setupResearchRoutes() {
	g := s.router.Group("/api")
	g.GET("/health", s.handleHealth)
	g.GET("/config", s.handleGetSystemConfig)
	g.GET("/supported-models", s.handleGetSupportedModels)
	g.GET("/crypto/config", s.cryptoHandler.HandleGetCryptoConfig)
	g.GET("/crypto/public-key", s.cryptoHandler.HandleGetPublicKey)
	authRoutes := g.Group("/", rateLimitMiddleware(s.authLimiter))
	authRoutes.POST("/register", s.handleRegister)
	authRoutes.POST("/login", s.handleLogin)
	authRoutes.POST("/reset-password", resetLimit(), s.handleResetPassword)
	p := g.Group("/", s.authMiddleware())
	p.POST("/logout", s.handleLogout)
	p.GET("/models", s.handleGetModelConfigs)
	p.POST("/models/:id/test", s.handleDirectTest)
	p.PUT("/models", s.handleUpdateModelConfigs)
	p.GET("/strategies", s.handleGetStrategies)
	p.GET("/strategies/active", s.handleGetActiveStrategy)
	p.GET("/strategies/default-config", s.handleGetDefaultStrategyConfig)
	p.POST("/strategies/preview-prompt", s.handlePreviewPrompt)
	p.GET("/strategies/:id", s.handleGetStrategy)
	p.POST("/strategies", s.handleCreateStrategy)
	p.PUT("/strategies/:id", s.handleUpdateStrategy)
	p.DELETE("/strategies/:id", s.handleDeleteStrategy)
	p.POST("/strategies/:id/activate", s.handleActivateStrategy)
	p.POST("/strategies/:id/duplicate", s.handleDuplicateStrategy)
	s.registerExtensionLibrary(p)
	s.registerSpotTestnet(p)
	s.registerPaper(p)
}
