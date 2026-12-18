package httpapi

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/beancount-gs/api/internal/db"
	"github.com/gin-gonic/gin"
)

func requireLedger(c *gin.Context, store *db.Store, minRole string) (*db.Ledger, bool) {
	user := CurrentUser(c)
	if user == nil {
		Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "未登录", nil)
		return nil, false
	}
	l, err := store.GetLedgerForUser(c.Request.Context(), c.Param("ledger_id"), user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			Error(c, http.StatusNotFound, "NOT_FOUND", "账本不存在或无权访问", nil)
			return nil, false
		}
		slog.Error("get ledger failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "查询账本失败", nil)
		return nil, false
	}
	if minRole == "editor" && l.Role == "viewer" {
		Error(c, http.StatusForbidden, "FORBIDDEN", "viewer 无写权限", nil)
		return nil, false
	}
	return l, true
}

func requireLedgerWrite(c *gin.Context, store *db.Store) (*db.Ledger, int64, bool) {
	l, ok := requireLedger(c, store, "editor")
	if !ok {
		return nil, 0, false
	}
	revision, ok := requireRevision(c)
	return l, revision, ok
}

func requireRevision(c *gin.Context) (int64, bool) {
	revision, err := strconv.ParseInt(c.GetHeader("If-Revision-Match"), 10, 64)
	if err != nil {
		Error(c, http.StatusUnprocessableEntity, "VALIDATION", "缺少或非法的 If-Revision-Match 头", nil)
		return 0, false
	}
	return revision, true
}
