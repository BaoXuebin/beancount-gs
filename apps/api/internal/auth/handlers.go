package auth

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/beancount-gs/api/internal/db"
	httpapi "github.com/beancount-gs/api/internal/http"
	"github.com/beancount-gs/api/internal/security"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handlers struct {
	Store      *db.Store
	PublicURL  string
	CookieName string
	SessionTTL time.Duration
}

func (h *Handlers) startSession(c *gin.Context, userID string) bool {
	token := security.RandomHex(32)
	expires := time.Now().UTC().Add(h.SessionTTL)
	if err := h.Store.CreateSession(c.Request.Context(), uuid.NewString(), userID, security.HashToken(token), expires); err != nil {
		slog.Error("create session failed", "err", err)
		httpapi.Error(c, http.StatusInternalServerError, "INTERNAL", "创建会话失败", nil)
		return false
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     h.CookieName,
		Secure:   c.Request.TLS != nil || strings.HasPrefix(h.PublicURL, "https://"),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(h.SessionTTL.Seconds()),
	})
	return true
}

func (h *Handlers) Logout(c *gin.Context) {
	token, err := c.Cookie(h.CookieName)
	if err == nil && token != "" {
		if err := h.Store.DeleteSession(c.Request.Context(), security.HashToken(token)); err != nil {
			slog.Error("delete session failed", "err", err)
		}
	}
	clearCookie(c, h.CookieName, "/")
	c.Status(http.StatusNoContent)
}

func clearCookie(c *gin.Context, name, path string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     path,
		HttpOnly: true,
		MaxAge:   -1,
	})
}
