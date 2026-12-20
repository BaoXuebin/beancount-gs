package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestChatConversationStore(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	owner, err := store.UpsertUser(ctx, "owner", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.UpsertUser(ctx, "other", "bob", "", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := store.CreateLedgerWithOwner(ctx, NewLedgerParams{
		ID: uuid.NewString(), Name: "home", DataPath: t.TempDir(), OperatingCurrency: "CNY",
	}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}

	conv, err := store.SaveChatTurn(ctx, ChatTurnParams{
		LedgerID: ledger.ID, UserID: owner.ID, Title: "午餐",
		UserContent: "午餐 20 元", AssistantContent: "确认区已更新。",
	})
	if err != nil {
		t.Fatal(err)
	}
	if conv.ID == "" || conv.Title != "午餐" || conv.CreatedAt == "" || conv.CreatedAt != conv.UpdatedAt {
		t.Fatalf("unexpected new conversation: %+v", conv)
	}
	same, err := store.SaveChatTurn(ctx, ChatTurnParams{
		ConversationID: conv.ID, LedgerID: ledger.ID, UserID: owner.ID,
		UserContent: "改成 25 元", AssistantContent: "已修改。",
	})
	if err != nil || same.ID != conv.ID || same.Title != "午餐" {
		t.Fatalf("append failed: %+v %v", same, err)
	}
	if exists, err := store.ChatConversationExists(ctx, ledger.ID, owner.ID, conv.ID); err != nil || !exists {
		t.Fatalf("exists: %v %v", exists, err)
	}
	if exists, err := store.ChatConversationExists(ctx, ledger.ID, other.ID, conv.ID); err != nil || exists {
		t.Fatalf("other user exists: %v %v", exists, err)
	}

	list, err := store.ListChatConversations(ctx, ledger.ID, owner.ID)
	if err != nil || len(list) != 1 || list[0].ID != conv.ID {
		t.Fatalf("list: %+v %v", list, err)
	}
	got, messages, err := store.GetChatConversation(ctx, ledger.ID, owner.ID, conv.ID)
	if err != nil || got.ID != conv.ID || len(messages) != 4 {
		t.Fatalf("get: %+v %+v %v", got, messages, err)
	}
	if messages[0].Role != "user" || messages[0].Content != "午餐 20 元" ||
		messages[1].Role != "assistant" || messages[1].Content != "确认区已更新。" ||
		messages[2].Role != "user" || messages[3].Role != "assistant" {
		t.Fatalf("unexpected messages: %+v", messages)
	}

	if _, _, err := store.GetChatConversation(ctx, ledger.ID, other.ID, conv.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cross-user read: %v", err)
	}
	if _, err := store.SaveChatTurn(ctx, ChatTurnParams{
		ConversationID: conv.ID, LedgerID: ledger.ID, UserID: other.ID,
		UserContent: "x", AssistantContent: "y",
	}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cross-user append: %v", err)
	}
	if err := store.DeleteChatConversation(ctx, ledger.ID, other.ID, conv.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cross-user delete: %v", err)
	}
	if err := store.DeleteChatConversation(ctx, ledger.ID, owner.ID, conv.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.GetChatConversation(ctx, ledger.ID, owner.ID, conv.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted conversation still readable: %v", err)
	}

	// 移除成员会级联删除其对话记录
	if ok, err := store.AddAccount(ctx, "", "carol", []byte("hash")); !ok || err != nil {
		t.Fatalf("add carol: %v %v", ok, err)
	}
	carolID, _, err := store.Credentials(ctx, "carol")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := store.SetMember(ctx, ledger.ID, owner.ID, "carol", "editor"); !ok || err != nil {
		t.Fatalf("add member: %v %v", ok, err)
	}
	if _, err := store.SaveChatTurn(ctx, ChatTurnParams{
		LedgerID: ledger.ID, UserID: carolID, Title: "carol 对话",
		UserContent: "你好", AssistantContent: "你好",
	}); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.RemoveMember(ctx, ledger.ID, owner.ID, carolID); !ok || err != nil {
		t.Fatalf("remove member: %v %v", ok, err)
	}
	if items, err := store.ListChatConversations(ctx, ledger.ID, carolID); err != nil || len(items) != 0 {
		t.Fatalf("member removal kept conversations: %+v %v", items, err)
	}
}
