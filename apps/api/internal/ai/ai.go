package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNotConfigured = errors.New("AI 未配置：请设置 AI_PROVIDER / AI_API_KEY / AI_MODEL")

// ErrEmptyResponse 模型返回了空内容（DeepSeek json_object 模式已知偶发问题）。
var ErrEmptyResponse = errors.New("AI 模型返回为空，请重试或调整输入")

type Config struct {
	Provider   string // openai | compatible | ollama | deepseek
	APIKey     string
	Model      string
	BaseURL    string
	HTTPClient *http.Client
}

func (c Config) Enabled() bool {
	return c.Provider != "" && c.Model != ""
}

type Client struct {
	mu   sync.RWMutex
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	base := cfg.BaseURL
	switch cfg.Provider {
	case "ollama":
		if base == "" {
			base = "http://localhost:11434/v1"
		}
	case "deepseek":
		if base == "" {
			base = "https://api.deepseek.com/v1"
		}
	default:
		if base == "" {
			base = "https://api.openai.com/v1"
		}
	}
	cfg.BaseURL = base
	c := &Client{cfg: cfg}
	if cfg.HTTPClient != nil {
		c.http = cfg.HTTPClient
	} else {
		c.http = &http.Client{Timeout: 60 * time.Second}
	}
	return c
}

func (c *Client) Enabled() bool {
	return c.Settings().Enabled()
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// ChatJSON 调用 OpenAI 兼容的 /chat/completions，要求模型返回 JSON。
// DeepSeek 的 json_object 模式存在偶发返回空内容的问题，首次失败会自动去掉
// response_format 重试一次（仅靠 prompt 引导输出 JSON，兼容更多模型 / 网关）。
func (c *Client) ChatJSON(ctx context.Context, system, user string, out any) error {
	c = NewClient(c.Settings())
	err := c.chatJSONOnce(ctx, system, user, out, true)
	if err == nil {
		return nil
	}
	// 空内容 / JSON 解析失败时才重试，避免重复无意义的网络请求
	if errors.Is(err, ErrEmptyResponse) || isJSONParseError(err) {
		if retryErr := c.chatJSONOnce(ctx, system, user, out, false); retryErr == nil {
			return nil
		}
	}
	return err
}

func (c *Client) chatJSONOnce(ctx context.Context, system string, user any, out any, useJSONMode bool) error {
	payload := map[string]any{
		"model": c.cfg.Model,
		"messages": []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		"temperature": 0.2,
	}
	if useJSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var chatResp struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := c.exchange(ctx, http.MethodPost, "/chat/completions", bytes.NewReader(body), &chatResp); err != nil {
		return err
	}
	if len(chatResp.Choices) == 0 {
		return errors.New("LLM 返回空结果")
	}
	content := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	if strings.TrimSpace(content) == "" {
		return ErrEmptyResponse
	}
	return json.Unmarshal([]byte(content), out)
}

type StatusError int

func (s StatusError) Error() string { return fmt.Sprintf("LLM 请求失败 HTTP %d", s) }

var ErrInvalidProbe = errors.New("模型服务返回格式不符合预期，请检查接口或模型")

func (c *Client) exchange(ctx context.Context, method, path string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" && c.cfg.Provider != "ollama" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return StatusError(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if json.Unmarshal(raw, out) != nil {
		return ErrInvalidProbe
	}
	return nil
}

func (c *Client) Models(ctx context.Context) ([]string, error) {
	var result struct{ Data []struct{ ID string } }
	if err := c.exchange(ctx, http.MethodGet, "/models", nil, &result); err != nil {
		return nil, err
	}
	names := []string{}
	seen := map[string]bool{}
	for _, item := range result.Data {
		id := strings.TrimSpace(item.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			names = append(names, id)
		}
	}
	sort.Strings(names)
	if result.Data == nil {
		return nil, ErrInvalidProbe
	}
	return names, nil
}

func (c *Client) TestConnection(ctx context.Context) error {
	var result struct{ OK bool }
	err := c.chatJSONOnce(ctx, "Return only JSON.", "Reply with {\"ok\":true}", &result, true)
	if err != nil {
		var status StatusError
		if errors.As(err, &status) || ctx.Err() != nil {
			return err
		}
		return ErrInvalidProbe
	}
	if !result.OK {
		return ErrInvalidProbe
	}
	return nil
}

func isJSONParseError(err error) bool {
	if err == nil {
		return false
	}
	var syntaxErr *json.SyntaxError
	return errors.As(err, &syntaxErr) || strings.Contains(err.Error(), "unexpected end of JSON input")
}

func (c *Client) Settings() Config { c.mu.RLock(); defer c.mu.RUnlock(); return c.cfg }
func (c *Client) Configure(cfg Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg.HTTPClient = c.cfg.HTTPClient
	c.cfg = NewClient(cfg).cfg
}

func (c *Client) ReceiptJSON(ctx context.Context, system, text, image string, out any) error {
	if image == "" {
		return c.ChatJSON(ctx, system, text, out)
	}
	content := []any{map[string]string{"type": "text", "text": text}, map[string]any{"type": "image_url", "image_url": map[string]string{"url": image}}}
	return NewClient(c.Settings()).chatJSONOnce(ctx, system, content, out, false)
}
