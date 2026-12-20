package httpapi

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
)

const maxSourceFileSize = 4 << 20

type SourceFileHandlers struct {
	Store   *db.Store
	Service *ledger.Service
}

func sourceFileParam(c *gin.Context) string {
	return strings.TrimPrefix(c.Param("path"), "/")
}

func (h *SourceFileHandlers) List(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "")
	if !ok {
		return
	}
	files, err := h.Service.ListSourceFiles(c.Request.Context(), *l)
	if err != nil {
		slog.Error("list source files failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "查询源文件失败", nil)
		return
	}
	c.JSON(http.StatusOK, files)
}

func (h *SourceFileHandlers) Get(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "")
	if !ok {
		return
	}
	content, err := h.Service.ReadSourceFile(c.Request.Context(), *l, sourceFileParam(c))
	if err != nil {
		h.writeSourceError(c, *l, err)
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(content))
}

func (h *SourceFileHandlers) Update(c *gin.Context) {
	l, revision, ok := requireLedgerWrite(c, h.Store)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxSourceFileSize+1))
	if err != nil {
		BadRequest(c, "读取请求体失败")
		return
	}
	if len(body) > maxSourceFileSize {
		Error(c, http.StatusUnprocessableEntity, "VALIDATION", "源文件不能超过 4 MiB", nil)
		return
	}
	user := CurrentUser(c)
	err = h.Service.WriteSourceFile(c.Request.Context(), *l, sourceFileParam(c), string(body), revision,
		ledger.Actor{UserID: user.ID, Login: user.Login})
	if err != nil {
		h.writeSourceError(c, *l, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *SourceFileHandlers) writeSourceError(c *gin.Context, l db.Ledger, err error) {
	switch {
	case errors.Is(err, db.ErrRevisionConflict):
		Error(c, http.StatusConflict, "LEDGER_STALE", "账本已被他人修改", map[string]any{"current_revision": l.Revision})
	case errors.Is(err, os.ErrNotExist):
		Error(c, http.StatusNotFound, "NOT_FOUND", "源文件不存在", nil)
	case errors.Is(err, ledger.ErrSourcePath), errors.Is(err, ledger.ErrSourceCheck):
		Error(c, http.StatusUnprocessableEntity, "VALIDATION", err.Error(), nil)
	default:
		slog.Error("source file operation failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "操作失败："+err.Error(), nil)
	}
}
