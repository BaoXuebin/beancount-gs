package db

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInitialized = errors.New("instance already initialized")
var ErrUnknownOwner = errors.New("existing owner not found or ambiguous")

func (s *Store) LoginState(ctx context.Context) (users, local bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users),
		EXISTS(SELECT 1 FROM users WHERE is_admin=1)`).Scan(&users, &local)
	return
}

func (s *Store) Credentials(ctx context.Context, login string) (id string, hash []byte, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT id,password_hash FROM users WHERE github_login=? AND password_hash IS NOT NULL", login).Scan(&id, &hash)
	return
}

func (s *Store) Bootstrap(ctx context.Context, login string, hash []byte, legacy bool) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	id := uuid.NewString()
	var initialized bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE is_admin=1)").Scan(&initialized); err != nil {
		return "", err
	}
	if initialized {
		return "", ErrInitialized
	}
	if legacy {
		var matches int
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MIN(id), ''), COUNT(*) FROM users WHERE github_login = ?`, login).Scan(&id, &matches); err != nil {
			return "", err
		}
		if matches != 1 {
			return "", ErrUnknownOwner
		}
	} else {
		result, err := tx.ExecContext(ctx, `INSERT INTO users (id, github_id, github_login, display_name, created_at)
		SELECT ?, 'local:admin', ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM users)`, id, login, login, now)
		if err != nil {
			return "", err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return "", ErrInitialized
		}

	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET is_admin=1,password_hash=? WHERE id=? AND is_admin=0`, hash, id); err != nil {
		return "", err
	}
	return id, tx.Commit()
}
