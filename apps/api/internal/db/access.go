package db

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Account struct {
	ID     string `json:"id"`
	Login  string `json:"login"`
	Active bool   `json:"active"`
	Admin  bool   `json:"is_admin"`
}

func (s *Store) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,github_login,password_hash IS NOT NULL,is_admin FROM users ORDER BY is_admin DESC, github_login`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var u Account
		if err := rows.Scan(&u.ID, &u.Login, &u.Active, &u.Admin); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Activation targets an explicit ID. Never overwrite a password or claim an old user by name.
func (s *Store) AddAccount(ctx context.Context, id, login string, hash []byte) (bool, error) {
	if id != "" {
		r, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=? AND github_login=? AND password_hash IS NULL
			AND NOT EXISTS (SELECT 1 FROM users WHERE github_login=? AND password_hash IS NOT NULL)`, hash, id, login, login)
		if err != nil {
			return false, err
		}
		n, err := r.RowsAffected()
		return n == 1, err
	}
	id = uuid.NewString()
	r, err := s.db.ExecContext(ctx, `INSERT INTO users(id,github_id,github_login,display_name,created_at,password_hash)
		SELECT ?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM users WHERE github_login=?)`, id, "local:"+id, login, login, time.Now().UTC().Format(time.RFC3339), hash, login)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

type Member struct {
	ID    string `json:"user_id"`
	Login string `json:"login"`
	Name  string `json:"display_name"`
	Role  string `json:"role"`
}

func (s *Store) Members(ctx context.Context, ledgerID string) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.github_login,u.display_name,m.role FROM ledger_members m
		JOIN users u ON u.id=m.user_id WHERE m.ledger_id=? ORDER BY m.role='owner' DESC,u.github_login`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Login, &m.Name, &m.Role); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) SetMember(ctx context.Context, ledgerID, owner, login, role string) (bool, error) {
	if role != "editor" && role != "viewer" {
		return false, nil
	}
	r, err := s.db.ExecContext(ctx, `INSERT INTO ledger_members (ledger_id,user_id,role)
		SELECT ?,id,? FROM users WHERE github_login=? AND password_hash IS NOT NULL
		AND EXISTS(SELECT 1 FROM ledger_members WHERE ledger_id=? AND user_id=? AND role='owner')
		ON CONFLICT(ledger_id,user_id) DO UPDATE SET role=excluded.role WHERE ledger_members.role!='owner'`, ledgerID, role, login, ledgerID, owner)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

func (s *Store) RemoveMember(ctx context.Context, ledgerID, owner, user string) (bool, error) {
	r, err := s.db.ExecContext(ctx, `DELETE FROM ledger_members WHERE ledger_id=? AND user_id=? AND role!='owner'
		AND EXISTS (SELECT 1 FROM ledger_members WHERE ledger_id=? AND user_id=? AND role='owner')`, ledgerID, user, ledgerID, owner)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
