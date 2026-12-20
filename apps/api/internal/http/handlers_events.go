package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
)

type EventHandlers struct {
	Store   *db.Store
	Service *ledger.Service
}

type eventJSON struct {
	Date        string `json:"date"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

func toEventJSON(ev ledger.Event) eventJSON {
	return eventJSON{Date: ev.Date, Type: ev.Type, Description: ev.Description}
}

func (h *EventHandlers) List(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "")
	if !ok {
		return
	}
	events, err := h.Service.ListEvents(c.Request.Context(), *l)
	if err != nil {
		slog.Error("list events failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "查询事件失败", nil)
		return
	}
	result := make([]eventJSON, 0, len(events))
	for _, ev := range events {
		result = append(result, toEventJSON(ev))
	}
	c.JSON(http.StatusOK, result)
}

func (h *EventHandlers) Create(c *gin.Context) {
	l, revision, ok := requireLedgerWrite(c, h.Store)
	if !ok {
		return
	}
	var form eventJSON
	if err := c.ShouldBindJSON(&form); err != nil {
		BadRequest(c, "参数错误："+err.Error())
		return
	}
	user := CurrentUser(c)
	created, err := h.Service.CreateEvent(c.Request.Context(), *l, ledger.Event{
		Date: form.Date, Type: form.Type, Description: form.Description,
	}, revision, ledger.Actor{UserID: user.ID, Login: user.Login})
	if err != nil {
		h.writeEventError(c, *l, err)
		return
	}
	c.JSON(http.StatusCreated, toEventJSON(created))
}

func (h *EventHandlers) Delete(c *gin.Context) {
	l, revision, ok := requireLedgerWrite(c, h.Store)
	if !ok {
		return
	}
	var form eventJSON
	if err := c.ShouldBindJSON(&form); err != nil {
		BadRequest(c, "参数错误："+err.Error())
		return
	}
	user := CurrentUser(c)
	if err := h.Service.DeleteEvent(c.Request.Context(), *l, ledger.Event{
		Date: form.Date, Type: form.Type, Description: form.Description,
	}, revision, ledger.Actor{UserID: user.ID, Login: user.Login}); err != nil {
		h.writeEventError(c, *l, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *EventHandlers) writeEventError(c *gin.Context, l db.Ledger, err error) {
	switch {
	case errors.Is(err, db.ErrRevisionConflict):
		Error(c, http.StatusConflict, "LEDGER_STALE", "账本已被他人修改", map[string]any{"current_revision": l.Revision})
	case errors.Is(err, ledger.ErrEventNotFound):
		Error(c, http.StatusNotFound, "NOT_FOUND", "事件不存在", nil)
	case errors.Is(err, ledger.ErrEvent):
		Error(c, http.StatusUnprocessableEntity, "VALIDATION", err.Error(), nil)
	default:
		slog.Error("event write failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "操作失败："+err.Error(), nil)
	}
}
