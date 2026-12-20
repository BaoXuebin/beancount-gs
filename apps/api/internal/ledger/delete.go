package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/beancount-gs/api/internal/db"
)

// DeleteLedger removes the ledger's metadata, data directory and snapshot repo.
// The caller must verify ownership and that confirm=true was provided. A
// non-empty DataRoot requires the data path to live under
// <DataRoot>/ledgers, so a malformed DB value cannot delete unrelated files.
func (s *Service) DeleteLedger(ctx context.Context, l db.Ledger) error {
	unlock := s.lockLedger(l.ID)
	defer unlock()

	if l.DataPath != "" {
		if err := validateLedgerDir(s.DataRoot, l.DataPath); err != nil {
			return err
		}
	}
	if err := s.Store.DeleteLedger(ctx, l.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if l.DataPath != "" {
		if err := os.RemoveAll(filepath.Clean(l.DataPath)); err != nil {
			return fmt.Errorf("删除账本目录失败: %w", err)
		}
	}
	if s.SnapshotRoot != "" {
		repo := filepath.Join(s.SnapshotRoot, l.ID+".git")
		if err := os.RemoveAll(repo); err != nil {
			return fmt.Errorf("删除账本快照失败: %w", err)
		}
	}
	return nil
}

func validateLedgerDir(dataRoot, dataPath string) error {
	if dataRoot == "" {
		return nil
	}
	rel, err := filepath.Rel(filepath.Join(dataRoot, "ledgers"), filepath.Clean(dataPath))
	if err != nil || filepath.Dir(rel) != "." || rel == "." {
		return fmt.Errorf("账本数据目录不在 data_root/ledgers 下: %s", dataPath)
	}
	return nil
}
