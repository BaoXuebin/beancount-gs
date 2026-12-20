package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/agent"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/gin-gonic/gin"
)

func TestChatConversationPersistence(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	u, err := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: "demo", Name: "demo", DataPath: t.TempDir(), OperatingCurrency: "CNY",
	}, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"notes\":\"请补充金额\"}"}}]}`)
	}))
	defer model.Close()
	base, err := agent.Load("")
	if err != nil {
		t.Fatal(err)
	}
	svc := &ledger.Service{
		Store: store, Skills: base,
		AI: ai.NewClient(ai.Config{Provider: "compatible", BaseURL: model.URL, Model: "demo", APIKey: "demo"}),
	}
	h := AIHandlers{Store: store, Service: svc}
	call := func(method, convID, body string, actor *db.User, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", actor)
		params := gin.Params{{Key: "ledger_id", Value: l.ID}}
		if convID != "" {
			params = append(params, gin.Param{Key: "conversation_id", Value: convID})
		}
		c.Params = params
		c.Request = httptest.NewRequest(method, "/ai/conversations", strings.NewReader(body))
		if method == http.MethodPost {
			h.Chat(c)
		} else {
			h.Conversations(c)
		}
		c.Writer.WriteHeaderNow()
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, convID, w.Code, w.Body.String())
		}
		return w.Body.String()
	}

	first := call(http.MethodPost, "", `{"messages":[{"role":"user","content":"昨天午餐花了多少钱？"}]}`, &u, http.StatusOK)
	var turn struct {
		ConversationID string `json:"conversation_id"`
		Notes          string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(first), &turn); err != nil {
		t.Fatal(err)
	}
	if turn.ConversationID == "" || turn.Notes != "请补充金额" {
		t.Fatalf("unexpected first turn: %s", first)
	}
	convID := turn.ConversationID
	second := call(http.MethodPost, convID,
		`{"conversation_id":"`+convID+`","messages":[{"role":"user","content":"昨天午餐花了多少钱？"},{"role":"assistant","content":"请补充金额"},{"role":"user","content":"20 元"}]}`,
		&u, http.StatusOK)
	if err := json.Unmarshal([]byte(second), &turn); err != nil || turn.ConversationID != convID {
		t.Fatalf("unexpected second turn: %s %v", second, err)
	}

	var list []struct {
		ID        string `json:"id"`
		Title     string `json:"title"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal([]byte(call(http.MethodGet, "", "", &u, http.StatusOK)), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != convID || list[0].Title != "昨天午餐花了多少钱？" || list[0].UpdatedAt == "" {
		t.Fatalf("unexpected list: %+v", list)
	}
	var detail struct {
		ID       string `json:"id"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(call(http.MethodGet, convID, "", &u, http.StatusOK)), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ID != convID || len(detail.Messages) != 4 ||
		detail.Messages[0].Role != "user" || detail.Messages[0].Content != "昨天午餐花了多少钱？" ||
		detail.Messages[1].Role != "assistant" || detail.Messages[1].Content != "请补充金额" ||
		detail.Messages[2].Content != "20 元" || detail.Messages[3].Content != "请补充金额" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	// 同账本其他成员看不到也不可续写或删除该成员的对话
	if ok, err := store.AddAccount(ctx, "", "bob", []byte("hash")); !ok || err != nil {
		t.Fatalf("add bob: %v %v", ok, err)
	}
	bobID, _, err := store.Credentials(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := store.SetMember(ctx, l.ID, u.ID, "bob", "editor"); !ok || err != nil {
		t.Fatalf("add member: %v %v", ok, err)
	}
	bob := &db.User{ID: bobID, Login: "bob"}
	var bobList []struct{ ID string }
	if err := json.Unmarshal([]byte(call(http.MethodGet, "", "", bob, http.StatusOK)), &bobList); err != nil || len(bobList) != 0 {
		t.Fatalf("bob should not see conversations: %+v %v", bobList, err)
	}
	call(http.MethodGet, convID, "", bob, http.StatusNotFound)
	call(http.MethodDelete, convID, "", bob, http.StatusNotFound)
	call(http.MethodPost, convID, `{"conversation_id":"`+convID+`","messages":[{"role":"user","content":"越权"}]}`, bob, http.StatusNotFound)

	call(http.MethodDelete, convID, "", &u, http.StatusNoContent)
	call(http.MethodGet, convID, "", &u, http.StatusNotFound)
	var empty []struct{ ID string }
	if err := json.Unmarshal([]byte(call(http.MethodGet, "", "", &u, http.StatusOK)), &empty); err != nil || len(empty) != 0 {
		t.Fatalf("conversation not deleted: %+v %v", empty, err)
	}
}
