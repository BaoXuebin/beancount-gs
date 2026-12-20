package db

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
)

type ChatConversation struct {
	ID        string
	LedgerID  string
	UserID    string
	Title     string
	CreatedAt string
	UpdatedAt string
}

type ChatMessage struct {
	Role      string
	Content   string
	CreatedAt string
}

type ChatTurnParams struct {
	ConversationID   string
	LedgerID         string
	UserID           string
	Title            string
	UserContent      string
	AssistantContent string
}

func (s *Store) ListChatConversations(ctx context.Context, ledgerID, userID string) ([]ChatConversation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ledger_id, user_id, title, created_at, updated_at
		FROM chat_conversations
		WHERE ledger_id = ? AND user_id = ?
		ORDER BY updated_at DESC, created_at DESC, id DESC
		LIMIT 100`, ledgerID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChatConversation, 0)
	for rows.Next() {
		var c ChatConversation
		if err := rows.Scan(&c.ID, &c.LedgerID, &c.UserID, &c.Title, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ChatConversationExists(ctx context.Context, ledgerID, userID, id string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM chat_conversations WHERE id = ? AND ledger_id = ? AND user_id = ?`,
		id, ledgerID, userID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) GetChatConversation(ctx context.Context, ledgerID, userID, id string) (ChatConversation, []ChatMessage, error) {
	var c ChatConversation
	err := s.db.QueryRowContext(ctx, `
		SELECT id, ledger_id, user_id, title, created_at, updated_at
		FROM chat_conversations WHERE id = ? AND ledger_id = ? AND user_id = ?`,
		id, ledgerID, userID).Scan(&c.ID, &c.LedgerID, &c.UserID, &c.Title, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT role, content, created_at FROM chat_messages
		WHERE conversation_id = ? ORDER BY id`, id)
	if err != nil {
		return c, nil, err
	}
	defer rows.Close()
	messages := make([]ChatMessage, 0)
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err != nil {
			return c, nil, err
		}
		messages = append(messages, m)
	}
	return c, messages, rows.Err()
}

// SaveChatTurn appends the user message and assistant reply atomically.
// An empty ConversationID creates a new conversation with Title.
func (s *Store) SaveChatTurn(ctx context.Context, p ChatTurnParams) (ChatConversation, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatConversation{}, err
	}
	defer tx.Rollback()

	var c ChatConversation
	if p.ConversationID == "" {
		title := p.Title
		if title == "" {
			title = "新对话"
		}
		c = ChatConversation{
			ID: uuid.NewString(), LedgerID: p.LedgerID, UserID: p.UserID,
			Title: title, CreatedAt: now, UpdatedAt: now,
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_conversations(id, ledger_id, user_id, title, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			c.ID, c.LedgerID, c.UserID, c.Title, c.CreatedAt, c.UpdatedAt); err != nil {
			return ChatConversation{}, err
		}
	} else {
		res, err := tx.ExecContext(ctx, `
			UPDATE chat_conversations SET updated_at = ?
			WHERE id = ? AND ledger_id = ? AND user_id = ?`,
			now, p.ConversationID, p.LedgerID, p.UserID)
		if err != nil {
			return ChatConversation{}, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return ChatConversation{}, err
		}
		if n == 0 {
			return ChatConversation{}, sql.ErrNoRows
		}
		if err := tx.QueryRowContext(ctx, `
			SELECT id, ledger_id, user_id, title, created_at, updated_at
			FROM chat_conversations WHERE id = ?`, p.ConversationID).
			Scan(&c.ID, &c.LedgerID, &c.UserID, &c.Title, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return ChatConversation{}, err
		}
		c.UpdatedAt = now
	}
	for _, m := range []struct {
		role, content string
	}{{"user", p.UserContent}, {"assistant", p.AssistantContent}} {
		if m.content == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO chat_messages(conversation_id, role, content, created_at)
			VALUES (?, ?, ?, ?)`, c.ID, m.role, m.content, now); err != nil {
			return ChatConversation{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ChatConversation{}, err
	}
	return c, nil
}

func (s *Store) DeleteChatConversation(ctx context.Context, ledgerID, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM chat_conversations WHERE id = ? AND ledger_id = ? AND user_id = ?`,
		id, ledgerID, userID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
