package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/beancount-gs/api/internal/db"
	httpapi "github.com/beancount-gs/api/internal/http"
	"github.com/beancount-gs/api/internal/security"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

var loginName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{2,31}$`)

type localAuth struct {
	*Handlers
	legacy   bool
	mu       sync.Mutex
	code     string
	attempts map[string]attempt
}

type attempt struct {
	failures int
	retryAt  time.Time
}

func (h *Handlers) RegisterLocal(api *gin.RouterGroup) (string, error) {
	users, local, err := h.Store.LoginState(context.Background())
	if err != nil {
		return "", err
	}
	a := &localAuth{Handlers: h, legacy: users && !local, attempts: make(map[string]attempt)}
	if !local {
		a.code = security.RandomHex(16)
	}
	api.GET("/setup", a.status)
	api.POST("/setup", a.initialize)
	api.POST("/auth/local", a.login)
	return a.code, nil
}

func (a *localAuth) status(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	_, local, err := a.Store.LoginState(c.Request.Context())
	if err != nil {
		unavailable(c)
		return
	}
	c.JSON(200, gin.H{"required": !local, "legacy": !local && a.legacy})
}

type credentials struct {
	ID       string `json:"id"`
	Login    string `json:"login"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

func readCredentials(c *gin.Context) (credentials, bool) {
	var f credentials
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ContentType() != "application/json" || c.GetHeader("Sec-Fetch-Site") == "cross-site" || c.ShouldBindJSON(&f) != nil {
		httpapi.BadRequest(c, "请检查提交的内容")
		return f, false
	}
	f.Login = strings.TrimSpace(f.Login)
	return f, true
}

func (h *Handlers) Accounts(c *gin.Context) {
	if u := httpapi.CurrentUser(c); u == nil || !u.IsAdmin {
		httpapi.Error(c, 403, "FORBIDDEN", "仅实例管理员可管理用户", nil)
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		users, err := h.Store.Accounts(ctx)
		if err != nil {
			unavailable(c)
			return
		}
		c.JSON(200, users)
		return
	}
	f, ok := readCredentials(c)
	if !ok {
		return
	}
	hash := passwordHash(c, f, f.ID != "")
	if hash == nil {
		return
	}
	ok, err := h.Store.AddAccount(ctx, f.ID, f.Login, hash)
	if err != nil {
		unavailable(c)
		return
	}
	if !ok {
		httpapi.Error(c, 409, "EXISTS", "账号已存在或无法启用", nil)
		return
	}
	c.Status(204)
}

func passwordHash(c *gin.Context, f credentials, existing bool) []byte {
	if f.Login == "" || (!existing && !loginName.MatchString(f.Login)) {
		httpapi.BadRequest(c, "账号须为 3–32 位英文、数字、下划线、点或短横线，不能以点或短横线开头")
		return nil
	}
	if utf8.RuneCountInString(strings.TrimSpace(f.Password)) < 12 || len(f.Password) > 72 {
		httpapi.BadRequest(c, "密码至少 12 个字符，最多 72 字节")
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(f.Password), 12)
	if err != nil {
		unavailable(c)
		return nil
	}
	return hash
}

func (a *localAuth) initialize(c *gin.Context) {
	f, ok := readCredentials(c)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.code == "" {
		httpapi.Error(c, 409, "INITIALIZED", "初始化已关闭，请刷新后登录", nil)
		return
	}
	if subtle.ConstantTimeCompare([]byte(a.code), []byte(strings.TrimSpace(f.Code))) != 1 {
		httpapi.Error(c, 403, "INVALID_CODE", "初始化码无效，请查看最近一次启动日志", nil)
		return
	}
	hash := passwordHash(c, f, a.legacy)
	if hash == nil {
		return
	}
	id, err := a.Store.Bootstrap(c.Request.Context(), f.Login, hash, a.legacy)
	if errors.Is(err, db.ErrUnknownOwner) {
		httpapi.BadRequest(c, "请填写旧实例中唯一匹配的原账号名")
		return
	}
	if errors.Is(err, db.ErrInitialized) {
		a.code = ""
		httpapi.Error(c, 409, "INITIALIZED", "初始化已完成，请刷新后登录", nil)
		return
	}
	if err != nil {
		unavailable(c)
		return
	}
	a.code = ""
	if a.startSession(c, id) {
		c.Status(http.StatusNoContent)
	}
}

func (a *localAuth) login(c *gin.Context) {
	f, ok := readCredentials(c)
	if !ok {
		return
	}
	// Bound bcrypt concurrency and track failed attempts separately for each user.
	if !a.mu.TryLock() {
		httpapi.Error(c, 429, "BUSY", "请稍后重试", nil)
		return
	}
	defer a.mu.Unlock()
	id, hash, err := a.Store.Credentials(c.Request.Context(), f.Login)
	state := a.attempts[id]
	if time.Now().Before(state.retryAt) {
		httpapi.Error(c, 429, "RATE_LIMIT", "尝试次数过多，请一分钟后再试", nil)
		return
	}
	if err != nil || len(f.Password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(f.Password)) != nil {
		state.failures++
		if state.failures >= 5 {
			state.retryAt = time.Now().Add(time.Minute)
			state.failures = 0
		}
		a.attempts[id] = state
		httpapi.Error(c, 401, "INVALID_LOGIN", "账号或密码错误", nil)
		return
	}
	delete(a.attempts, id)
	if a.startSession(c, id) {
		c.Status(http.StatusNoContent)
	}
}

func unavailable(c *gin.Context) {
	httpapi.Error(c, 500, "INTERNAL", "无法读取或保存实例设置，请检查数据库", nil)
}
