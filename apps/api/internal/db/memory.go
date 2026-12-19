package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type MemoryRule struct {
	Keyword  string `json:"keyword"`
	Payment  string `json:"payment"`
	Category string `json:"category"`
}

type Preferences struct {
	Learning bool         `json:"learning"`
	Payment  string       `json:"payment"`
	Rules    []MemoryRule `json:"rules"`
}

type Example struct{ Currency, Payment, Category, Merchant, Habit string }

func (s *Store) Preferences(ctx context.Context, ledger, user string) (Preferences, []Example, error) {
	p := Preferences{Learning: true, Rules: []MemoryRule{}}
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT learning,payment,rules FROM agent_preferences WHERE ledger_id=? AND user_id=?", ledger, user).Scan(&p.Learning, &p.Payment, &raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &p.Rules)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT currency,payment,category,merchant,habit FROM agent_examples WHERE ledger_id=? AND user_id=? ORDER BY seq DESC LIMIT 200", ledger, user)
	if err != nil {
		return p, nil, err
	}
	defer rows.Close()
	var samples []Example
	for rows.Next() {
		var e Example
		if err := rows.Scan(&e.Currency, &e.Payment, &e.Category, &e.Merchant, &e.Habit); err != nil {
			return p, nil, err
		}
		samples = append(samples, e)
	}
	return p, samples, rows.Err()
}

func (s *Store) SavePreferences(ctx context.Context, ledger, user string, p Preferences, clear bool) error {
	raw, err := json.Marshal(p.Rules)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO agent_preferences(ledger_id,user_id,learning,payment,rules) VALUES(?,?,?,?,?)
 ON CONFLICT(ledger_id,user_id) DO UPDATE SET learning=excluded.learning,payment=excluded.payment,rules=excluded.rules`, ledger, user, p.Learning, p.Payment, string(raw))
	if err != nil {
		return err
	}
	if clear {
		if _, err = tx.ExecContext(ctx, "DELETE FROM agent_examples WHERE ledger_id=? AND user_id=?", ledger, user); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Retire a replaced/deleted transaction even if another editor made the correction.
func (s *Store) UpdateExample(ctx context.Context, ledger, user, oldID, newID string, e *Example) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if oldID != "" {
		if _, err = tx.ExecContext(ctx, "DELETE FROM agent_examples WHERE ledger_id=? AND txn=?", ledger, oldID); err != nil {
			return err
		}
	}
	if e != nil && newID != "" {
		_, err = tx.ExecContext(ctx, `INSERT INTO agent_examples(ledger_id,user_id,txn,currency,payment,category,merchant,habit)
 SELECT ?,?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM agent_preferences WHERE ledger_id=? AND user_id=? AND learning=0)`, ledger, user, newID, e.Currency, e.Payment, e.Category, e.Merchant, e.Habit, ledger, user)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM agent_examples WHERE ledger_id=? AND user_id=? AND seq IN
 (SELECT seq FROM agent_examples WHERE ledger_id=? AND user_id=? ORDER BY seq DESC LIMIT -1 OFFSET 200)`, ledger, user, ledger, user)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
