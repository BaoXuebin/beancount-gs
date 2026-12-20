package ledger

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/repository"
)

func (s *Service) snapshotRepoPath(l db.Ledger) string {
	if s.SnapshotRoot != "" {
		return filepath.Join(s.SnapshotRoot, l.ID+".git")
	}
	key := l.ID
	if key == "" {
		key = filepath.Base(l.DataPath)
	}
	return filepath.Join(filepath.Dir(l.DataPath), ".beanly-backups", key+".git")
}

func (s *Service) snapshot(ctx context.Context, l db.Ledger, actor Actor, action, object string) error {
	if !l.IsBak {
		return nil
	}
	message := strings.TrimSpace(strings.Join([]string{actor.Login, action, object}, " "))
	if message == "" {
		message = "snapshot"
	}
	if err := repository.CommitSnapshot(ctx, s.snapshotRepoPath(l), l.DataPath, message); err != nil {
		return fmt.Errorf("写前快照失败: %w", err)
	}
	return nil
}
