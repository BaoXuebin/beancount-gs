package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/beancount-gs/api/internal/db"
	"github.com/gin-gonic/gin"
)

type AuditHandlers struct {
	Store *db.Store
}

type auditLogJSON struct {
	ID        int64          `json:"id"`
	LedgerID  string         `json:"ledger_id"`
	UserID    string         `json:"user_id"`
	Actor     string         `json:"actor"`
	Action    string         `json:"action"`
	Object    string         `json:"object"`
	Detail    map[string]any `json:"detail,omitempty"`
	CreatedAt string         `json:"created_at"`
}

func parseAuditDetail(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var detail map[string]any
	if err := json.Unmarshal([]byte(raw), &detail); err == nil {
		return detail
	}
	return map[string]any{"message": raw}
}

func (h *AuditHandlers) List(c *gin.Context) {
	user := CurrentUser(c)
	if user == nil {
		Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "未登录", nil)
		return
	}
	ledgerID := strings.TrimSpace(c.Query("ledger_id"))
	if ledgerID == "" {
		BadRequest(c, "缺少 ledger_id")
		return
	}
	ctx := c.Request.Context()
	l, err := h.Store.GetLedgerForUser(ctx, ledgerID, user.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			Error(c, http.StatusNotFound, "NOT_FOUND", "账本不存在或无权访问", nil)
			return
		}
		slog.Error("get ledger for audit logs failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "查询账本失败", nil)
		return
	}
	if l.Role != "owner" {
		Error(c, http.StatusForbidden, "FORBIDDEN", "仅账本所有者可查看审计日志", nil)
		return
	}
	limit := 50
	if n, err := strconv.Atoi(c.Query("limit")); err == nil {
		limit = n
	}
	logs, err := h.Store.ListAuditLogs(ctx, ledgerID, limit)
	if err != nil {
		slog.Error("list audit logs failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "查询审计日志失败", nil)
		return
	}
	result := make([]auditLogJSON, 0, len(logs))
	for _, log := range logs {
		result = append(result, auditLogJSON{
			ID: log.ID, LedgerID: log.LedgerID, UserID: log.UserID,
			Actor: log.Actor, Action: log.Action, Object: log.Object,
			Detail: parseAuditDetail(log.Detail), CreatedAt: log.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, result)
}
