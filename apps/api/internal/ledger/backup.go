package ledger

import (
	"context"
	"fmt"
	"strconv"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/repository"
)

// ImportBackup 将已通过校验的备份目录（srcDir）内容导入账本：
// 先 CAS 递增修订号，再把当前状态提交到 Git 快照仓库，最后覆盖写入备份文件并记录审计日志。
func (s *Service) ImportBackup(ctx context.Context, l db.Ledger, srcDir string, expectedRevision int64, actor Actor) (int64, error) {
	unlock := s.lockLedger(l.ID)
	defer unlock()

	newRev, err := s.Store.CompareAndBumpRevision(ctx, l.ID, expectedRevision)
	if err != nil {
		return 0, err
	}
	if err := s.snapshot(ctx, l, actor, "import_backup", "revision:"+strconv.FormatInt(newRev, 10)); err != nil {
		return 0, err
	}
	if _, err := repository.CopyTree(srcDir, l.DataPath); err != nil {
		return 0, fmt.Errorf("写入备份文件失败: %w", err)
	}
	if err := s.audit(ctx, l, actor, "import_backup", "revision:"+strconv.FormatInt(newRev, 10)); err != nil {
		return 0, err
	}
	return newRev, nil
}
