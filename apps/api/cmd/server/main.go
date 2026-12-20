package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/beancount-gs/api/internal/agent"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/auth"
	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/config"
	"github.com/beancount-gs/api/internal/db"
	httpapi "github.com/beancount-gs/api/internal/http"
	"github.com/beancount-gs/api/internal/http/gen"
	"github.com/beancount-gs/api/internal/ledger"
	mcpapi "github.com/beancount-gs/api/internal/mcp"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/gin-gonic/gin"
)

// version 由构建时注入：-ldflags "-X main.version=v2.0.0"
var version = "v2.0.0-dev"

func main() {
	var configPath string
	var port int
	var dbPath string
	flag.StringVar(&configPath, "config", "", "配置文件路径（默认 ./config.yaml，不存在则自动生成）")
	flag.IntVar(&port, "p", 0, "服务端口（覆盖配置文件）")
	flag.StringVar(&dbPath, "db", "", "SQLite 数据库路径（覆盖配置文件）")
	flag.Parse()
	if configPath == "" {
		configPath = os.Getenv("BGS_CONFIG")
	}
	if configPath == "" {
		configPath = "config.yaml"
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		slog.Error("failed to load config", "path", configPath, "err", err)
		os.Exit(1)
	}
	if port != 0 {
		cfg.Port = port
	}
	if dbPath != "" {
		cfg.DBPath = dbPath
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		slog.Error("failed to open database", "path", cfg.DBPath, "err", err)
		os.Exit(1)
	}
	defer store.Close()
	slog.Info("database ready", "path", cfg.DBPath)
	if err := repository.EnsureDataRoot(cfg.DataRoot); err != nil {
		slog.Error("failed to prepare data root", "path", cfg.DataRoot, "err", err)
		os.Exit(1)
	}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(httpapi.RequestLogger(), gin.Recovery())

	api := router.Group("/api/v2")
	api.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	api.GET("/version", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"version": version})
	})
	// 暴露 OpenAPI 契约，供文档页 / 客户端生成使用
	api.GET("/openapi.json", func(c *gin.Context) {
		swagger, err := gen.GetSwagger()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, swagger)
	})

	outbound := newHTTPClient(cfg.HTTPProxy, 15*time.Second)
	authHandlers := &auth.Handlers{
		Store:      store,
		PublicURL:  cfg.PublicURL,
		CookieName: cfg.SessionCookie,
		SessionTTL: 30 * 24 * time.Hour,
	}

	setupCode, err := authHandlers.RegisterLocal(api)
	if err != nil {
		slog.Error("failed to check setup state", "err", err)
		os.Exit(1)
	}
	if setupCode != "" {
		slog.Info("Beanly 首次部署 · 一次性初始化码（请勿分享）", "setup_code", setupCode)
	}
	api.POST("/auth/logout", authHandlers.Logout)

	authed := api.Group("", httpapi.RequireSession(store, cfg.SessionCookie))
	authed.GET("/users/me", usersMe)
	authed.GET("/users", authHandlers.Accounts)
	authed.POST("/users", authHandlers.Accounts)

	aiClient := ai.NewClient(ai.Config{
		Provider: cfg.AIProvider, APIKey: cfg.AIAPIKey, Model: cfg.AIModel,
		BaseURL: cfg.AIBaseURL, HTTPClient: outbound,
	})
	skills, err := agent.Load(os.Getenv("BEANLY_SKILLS_DIR"))
	if err != nil {
		slog.Error("load Beanly skills", "err", err)
		os.Exit(1)
	}
	ledgerService := &ledger.Service{
		Skills: skills, Store: store, Engine: beancount.NewWorker(), AI: aiClient,
		SnapshotRoot: filepath.Join(cfg.DataRoot, "backups", "git"),
		DataRoot:     cfg.DataRoot,
	}
	ledgerHandlers := &httpapi.LedgerHandlers{
		Store:       store,
		Service:     ledgerService,
		DataRoot:    cfg.DataRoot,
		TemplateDir: cfg.TemplateDir,
	}
	authed.GET("/ledgers", ledgerHandlers.List)
	authed.GET("/ledgers/:ledger_id/members", ledgerHandlers.Members)
	authed.POST("/ledgers/:ledger_id/members", ledgerHandlers.Members)
	authed.DELETE("/ledgers/:ledger_id/members/:user_id", ledgerHandlers.Members)
	authed.POST("/ledgers", ledgerHandlers.Create)
	authed.GET("/ledgers/:ledger_id", ledgerHandlers.Get)
	authed.DELETE("/ledgers/:ledger_id", ledgerHandlers.Delete)
	authed.GET("/ledgers/:ledger_id/revision", ledgerHandlers.Revision)

	backupHandlers := &httpapi.BackupHandlers{Store: store, Service: ledgerService, DataRoot: cfg.DataRoot}
	authed.POST("/ledgers/import", backupHandlers.ImportAsNew)
	authed.POST("/ledgers/:ledger_id/import", backupHandlers.ImportInto)
	txnHandlers := &httpapi.TransactionHandlers{Store: store, Service: ledgerService}
	authed.POST("/ledgers/:ledger_id/receipts/recognize", txnHandlers.RecognizeReceipt)
	authed.POST("/ledgers/:ledger_id/receipts", txnHandlers.SaveReceipt)
	authed.GET("/ledgers/:ledger_id/receipts/:receipt_id", txnHandlers.DownloadReceipt)
	authed.GET("/ledgers/:ledger_id/transactions", txnHandlers.List)
	authed.POST("/ledgers/:ledger_id/transactions", txnHandlers.Create)
	authed.GET("/ledgers/:ledger_id/transactions/:transaction_id", txnHandlers.Get)
	authed.PUT("/ledgers/:ledger_id/transactions/:transaction_id", txnHandlers.Update)
	authed.DELETE("/ledgers/:ledger_id/transactions/:transaction_id", txnHandlers.Delete)
	authed.GET("/ledgers/:ledger_id/transactions/:transaction_id/raw", txnHandlers.RawText)
	authed.PUT("/ledgers/:ledger_id/transactions/:transaction_id/raw", txnHandlers.UpdateRawText)

	accountHandlers := &httpapi.AccountHandlers{Store: store, Service: ledgerService}
	authed.GET("/ledgers/:ledger_id/accounts", accountHandlers.List)
	authed.POST("/ledgers/:ledger_id/accounts", accountHandlers.Open)
	authed.POST("/ledgers/:ledger_id/accounts/batch", accountHandlers.BatchOpen)
	authed.GET("/ledgers/:ledger_id/accounts/:account", accountHandlers.Get)
	authed.POST("/ledgers/:ledger_id/accounts/:account", accountHandlers.Close)
	authed.PUT("/ledgers/:ledger_id/accounts/:account", accountHandlers.Reopen)
	authed.POST("/ledgers/:ledger_id/accounts/:account/balance", accountHandlers.Balance)

	currencyHandlers := &httpapi.CurrencyHandlers{Store: store, Service: ledgerService}
	authed.GET("/ledgers/:ledger_id/currencies", currencyHandlers.List)
	authed.POST("/ledgers/:ledger_id/currencies", currencyHandlers.Add)
	authed.POST("/ledgers/:ledger_id/currencies/sync", currencyHandlers.Sync)

	statsHandlers := &httpapi.StatsHandlers{Store: store, Service: ledgerService}
	authed.GET("/ledgers/:ledger_id/stats/total", statsHandlers.Total)
	authed.GET("/ledgers/:ledger_id/stats/payee", statsHandlers.Payee)
	authed.GET("/ledgers/:ledger_id/stats/account-trend", statsHandlers.Trend)
	authed.GET("/ledgers/:ledger_id/stats/account-flow", statsHandlers.Flow)
	authed.GET("/ledgers/:ledger_id/months", statsHandlers.Months)

	importHandlers := &httpapi.ImportHandlers{Store: store, Service: ledgerService}
	authed.POST("/ledgers/:ledger_id/imports/:source", importHandlers.Preview)
	authed.POST("/ledgers/:ledger_id/imports/:source/confirm", importHandlers.Confirm)

	eventHandlers := &httpapi.EventHandlers{Store: store, Service: ledgerService}
	authed.GET("/ledgers/:ledger_id/events", eventHandlers.List)
	authed.POST("/ledgers/:ledger_id/events", eventHandlers.Create)
	authed.DELETE("/ledgers/:ledger_id/events", eventHandlers.Delete)

	sourceFileHandlers := &httpapi.SourceFileHandlers{Store: store, Service: ledgerService}
	authed.GET("/ledgers/:ledger_id/source-files", sourceFileHandlers.List)
	authed.GET("/ledgers/:ledger_id/source-files/*path", sourceFileHandlers.Get)
	authed.PUT("/ledgers/:ledger_id/source-files/*path", sourceFileHandlers.Update)

	mcpServer := mcpapi.New(store, ledgerService, cfg.DataRoot)
	aiHandlers := &httpapi.AIHandlers{Store: store, Service: ledgerService, MCP: mcpServer}
	if err := aiHandlers.LoadSettings(); err != nil {
		slog.Error("load model settings", "err", err)
		os.Exit(1)
	}
	authed.GET("/settings/ai", aiHandlers.Settings)
	authed.PUT("/settings/ai", aiHandlers.Settings)
	authed.POST("/settings/ai/models", aiHandlers.Models)
	authed.POST("/settings/ai/test", aiHandlers.TestModel)
	authed.POST("/ledgers/:ledger_id/ai/record", aiHandlers.Record)
	authed.POST("/ledgers/:ledger_id/ai/record/batch", aiHandlers.RecordBatch)
	authed.GET("/ledgers/:ledger_id/skills", aiHandlers.Skills)
	authed.POST("/ledgers/:ledger_id/skills", aiHandlers.Skills)
	authed.GET("/ledgers/:ledger_id/skills/depreciation.zip", aiHandlers.Skills)
	authed.PUT("/ledgers/:ledger_id/skills/:skill_id", aiHandlers.Skills)
	authed.DELETE("/ledgers/:ledger_id/skills/:skill_id", aiHandlers.Skills)
	authed.GET("/ledgers/:ledger_id/ai/memory", aiHandlers.Memory)
	authed.PUT("/ledgers/:ledger_id/ai/memory", aiHandlers.Memory)
	authed.GET("/ledgers/:ledger_id/ai/conversations", aiHandlers.Conversations)
	authed.GET("/ledgers/:ledger_id/ai/conversations/:conversation_id", aiHandlers.Conversations)
	authed.DELETE("/ledgers/:ledger_id/ai/conversations/:conversation_id", aiHandlers.Conversations)
	authed.POST("/ledgers/:ledger_id/ai/record/chat", aiHandlers.Chat)
	authed.POST("/ledgers/:ledger_id/ai/accounts", aiHandlers.Accounts)
	authed.POST("/ledgers/:ledger_id/ai/summarize", aiHandlers.Summarize)
	authed.GET("/ledgers/:ledger_id/ai/insights", aiHandlers.Insights)

	keyHandlers := &httpapi.KeyHandlers{Store: store}
	authed.GET("/api-keys", keyHandlers.List)
	authed.POST("/api-keys", keyHandlers.Create)
	authed.DELETE("/api-keys/:key_id", keyHandlers.Revoke)
	auditHandlers := &httpapi.AuditHandlers{Store: store}
	authed.GET("/audit-logs", auditHandlers.List)

	// MCP Server（Streamable HTTP，Bearer API Key 认证）

	api.Any("/mcp", httpapi.RequireApiKey(store), gin.WrapH(mcpServer))

	addr := ":" + strconv.Itoa(cfg.Port)
	srv := &http.Server{Addr: addr, Handler: router}

	go func() {
		slog.Info("Beanly API listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("shutdown error", "err", err)
	}
	slog.Info("server stopped")
}

func usersMe(c *gin.Context) {
	user := httpapi.CurrentUser(c)
	if user == nil {
		httpapi.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "未登录", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":           user.ID,
		"is_admin":     user.IsAdmin,
		"login":        user.Login,
		"display_name": user.DisplayName,
		"email":        user.Email,
		"created_at":   user.CreatedAt,
	})
}

// newHTTPClient 创建带可选代理与超时的出站 HTTP 客户端。
func newHTTPClient(proxy string, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != "" {
		if u, err := url.Parse(proxy); err == nil {
			transport.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Transport: transport, Timeout: timeout}
}
