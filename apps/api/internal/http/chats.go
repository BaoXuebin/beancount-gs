package httpapi

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
)

type chatConversationJSON struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type chatMessageJSON struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at"`
}

func toChatConversationJSON(c db.ChatConversation) chatConversationJSON {
	return chatConversationJSON{ID: c.ID, Title: c.Title, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

func chatTitle(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	if text == "" {
		return "新对话"
	}
	return text
}

func (h *AIHandlers) Conversations(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "editor")
	if !ok {
		return
	}
	user := CurrentUser(c)
	ctx := c.Request.Context()
	id := c.Param("conversation_id")
	switch c.Request.Method {
	case http.MethodDelete:
		if err := h.Store.DeleteChatConversation(ctx, l.ID, user.ID, id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				Error(c, http.StatusNotFound, "NOT_FOUND", "对话不存在", nil)
				return
			}
			slog.Error("delete chat conversation failed", "err", err)
			Error(c, http.StatusInternalServerError, "INTERNAL", "删除对话失败", nil)
			return
		}
		c.Status(http.StatusNoContent)
	case http.MethodGet:
		if id == "" {
			items, err := h.Store.ListChatConversations(ctx, l.ID, user.ID)
			if err != nil {
				slog.Error("list chat conversations failed", "err", err)
				Error(c, http.StatusInternalServerError, "INTERNAL", "查询对话列表失败", nil)
				return
			}
			result := make([]chatConversationJSON, 0, len(items))
			for _, item := range items {
				result = append(result, toChatConversationJSON(item))
			}
			c.JSON(http.StatusOK, result)
			return
		}
		conv, messages, err := h.Store.GetChatConversation(ctx, l.ID, user.ID, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				Error(c, http.StatusNotFound, "NOT_FOUND", "对话不存在", nil)
				return
			}
			slog.Error("get chat conversation failed", "err", err)
			Error(c, http.StatusInternalServerError, "INTERNAL", "查询对话失败", nil)
			return
		}
		out := make([]chatMessageJSON, 0, len(messages))
		for _, m := range messages {
			out = append(out, chatMessageJSON{Role: m.Role, Content: m.Content, CreatedAt: m.CreatedAt})
		}
		c.JSON(http.StatusOK, gin.H{
			"id": conv.ID, "title": conv.Title,
			"created_at": conv.CreatedAt, "updated_at": conv.UpdatedAt,
			"messages": out,
		})
	default:
		Error(c, http.StatusMethodNotAllowed, "METHOD", "不支持的请求方法", nil)
	}
}

func (h *AIHandlers) respondChatTurn(c *gin.Context, l db.Ledger, userID, conversationID, userText string, task ledger.TaskState, notes string, extra gin.H) {
	content := notes
	if content == "" {
		content = "确认区已更新。"
	}
	conv, err := h.Store.SaveChatTurn(c.Request.Context(), db.ChatTurnParams{
		ConversationID:   conversationID,
		LedgerID:         l.ID,
		UserID:           userID,
		Title:            chatTitle(userText),
		UserContent:      userText,
		AssistantContent: content,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			Error(c, http.StatusNotFound, "NOT_FOUND", "对话不存在", nil)
			return
		}
		slog.Error("save chat turn failed", "err", err)
		Error(c, http.StatusInternalServerError, "INTERNAL", "保存对话失败", nil)
		return
	}
	body := gin.H{"task": task, "notes": notes, "conversation_id": conv.ID}
	for key, value := range extra {
		body[key] = value
	}
	c.JSON(http.StatusOK, body)
}
