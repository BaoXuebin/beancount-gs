package httpapi

import (
	"context"
	"errors"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (h *AIHandlers) LoadSettings() error {
	m, err := h.Store.ModelSettings(context.Background())
	if err == nil && m != nil {
		h.configure(*m)
	}
	return err
}
func (h *AIHandlers) configure(m db.ModelSettings) {
	h.Service.AI.Configure(ai.Config{Provider: m.Provider, Model: m.Model, BaseURL: m.BaseURL, APIKey: m.APIKey})
}
func (h *AIHandlers) Settings(c *gin.Context) {
	admin := CurrentUser(c).IsAdmin
	if !admin && c.Request.Method != "GET" {
		Error(c, 403, "FORBIDDEN", "仅管理员可配置模型", nil)
		return
	}
	h.settingsMu.Lock()
	defer h.settingsMu.Unlock()
	cfg := h.Service.AI.Settings()
	if c.Request.Method == "PUT" {
		m, ok := modelInput(c, cfg, true)
		if !ok {
			return
		}
		if err := h.Store.SaveModelSettings(c.Request.Context(), m); err != nil {
			Error(c, 500, "INTERNAL", "配置保存失败", nil)
			return
		}
		h.configure(m)
		cfg = h.Service.AI.Settings()
	}
	data := gin.H{"admin": admin, "provider": cfg.Provider, "model": cfg.Model, "enabled": cfg.Enabled()}
	if admin {
		data["base_url"] = cfg.BaseURL
		data["has_key"] = cfg.APIKey != ""
	}
	c.JSON(200, data)
}

func modelInput(c *gin.Context, cfg ai.Config, requireModel bool) (db.ModelSettings, bool) {
	var m db.ModelSettings
	if c.ShouldBindJSON(&m) != nil {
		BadRequest(c, "配置格式错误")
		return m, false
	}
	m.Model = strings.TrimSpace(m.Model)
	m.BaseURL = strings.TrimRight(strings.TrimSpace(m.BaseURL), "/")
	m.APIKey = strings.TrimSpace(m.APIKey)
	switch m.Provider {
	case "ollama", "deepseek", "openai", "compatible":
	default:
		BadRequest(c, "请选择模型提供商")
		return m, false
	}
	u, err := url.Parse(m.BaseURL)
	if (requireModel && m.Model == "") || err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		BadRequest(c, "请填写模型名与有效的 HTTP(S) API 根地址")
		return m, false
	}
	if m.APIKey == "" && m.Provider == cfg.Provider && m.BaseURL == strings.TrimRight(cfg.BaseURL, "/") {
		m.APIKey = cfg.APIKey
	}
	if m.Provider == "ollama" {
		m.APIKey = ""
	}
	if m.APIKey == "" && (m.Provider == "openai" || m.Provider == "deepseek") {
		BadRequest(c, "请填写 API Key")
		return m, false
	}

	return m, true
}

func (h *AIHandlers) probe(c *gin.Context, test bool) {
	user := CurrentUser(c)
	if user == nil || !user.IsAdmin {
		Error(c, 403, "FORBIDDEN", "仅管理员可测试模型", nil)
		return
	}
	cfg := h.Service.AI.Settings()
	m, ok := modelInput(c, cfg, test)
	if !ok {
		return
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if cfg.HTTPClient != nil {
		client.Transport = cfg.HTTPClient.Transport
	}
	probe := ai.NewClient(ai.Config{Provider: m.Provider, BaseURL: m.BaseURL, Model: m.Model, APIKey: m.APIKey, HTTPClient: &client})
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	start := time.Now()
	var err error
	if test {
		err = probe.TestConnection(ctx)
		if err == nil {
			c.JSON(200, gin.H{"latency_ms": time.Since(start).Milliseconds()})
			return
		}
	} else {
		var models []string
		models, err = probe.Models(ctx)
		if err == nil {
			c.JSON(200, gin.H{"models": models})
			return
		}
	}
	message := "无法连接模型服务，请检查地址和网络"
	var status ai.StatusError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		message = "模型服务响应超时"
	case errors.As(err, &status):
		message = status.Error()
	case errors.Is(err, ai.ErrInvalidProbe):
		message = err.Error()
	}
	Error(c, 502, "MODEL_REQUEST_FAILED", message, nil)
}
func (h *AIHandlers) Models(c *gin.Context)    { h.probe(c, false) }
func (h *AIHandlers) TestModel(c *gin.Context) { h.probe(c, true) }
