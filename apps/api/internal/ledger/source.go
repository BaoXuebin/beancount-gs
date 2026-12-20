package ledger

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/repository"
)

var (
	ErrSourcePath  = errors.New("无效的源文件路径")
	ErrSourceCheck = errors.New("源文件校验失败")
)

func (s *Service) ListSourceFiles(_ context.Context, l db.Ledger) ([]string, error) {
	root := filepath.Clean(l.DataPath)
	files := make([]string, 0)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != root && d.IsDir() {
			if d.Name() == "bak" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(strings.ToLower(rel), ".bean") {
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

func sourceFilePath(l db.Ledger, rel string) (string, string, error) {
	rel = strings.TrimPrefix(strings.TrimSpace(rel), "/")
	if rel == "" || strings.Contains(rel, `\`) || strings.ContainsRune(rel, '\x00') {
		return "", "", fmt.Errorf("%w：路径不能为空", ErrSourcePath)
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", "", fmt.Errorf("%w：路径越界", ErrSourcePath)
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".bean") {
		return "", "", fmt.Errorf("%w：仅支持 .bean 文件", ErrSourcePath)
	}
	first, _, _ := strings.Cut(clean, "/")
	if first == "bak" || strings.HasPrefix(first, ".") {
		return "", "", fmt.Errorf("%w：不允许访问该目录", ErrSourcePath)
	}
	root := filepath.Clean(l.DataPath)
	target := filepath.Join(root, filepath.FromSlash(clean))
	if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%w：路径越界", ErrSourcePath)
	}
	return target, clean, nil
}

func (s *Service) ReadSourceFile(_ context.Context, l db.Ledger, rel string) (string, error) {
	target, _, err := sourceFilePath(l, rel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(target)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w：文件不存在", ErrSourcePath)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func (s *Service) WriteSourceFile(ctx context.Context, l db.Ledger, rel, content string, expectedRevision int64, actor Actor) error {
	unlock := s.lockLedger(l.ID)
	defer unlock()
	target, clean, err := sourceFilePath(l, rel)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w：文件不存在", ErrSourcePath)
	}

	tmp, err := os.MkdirTemp("", "beanly-source-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if _, err := repository.SnapshotTree(l.DataPath, tmp); err != nil {
		return fmt.Errorf("创建校验副本失败: %w", err)
	}
	candidate := filepath.Join(tmp, filepath.FromSlash(clean))
	if err := os.WriteFile(candidate, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入校验副本失败: %w", err)
	}
	if s.Engine != nil {
		issues, err := s.Engine.Check(ctx, filepath.Join(tmp, "index.bean"))
		if err != nil {
			return fmt.Errorf("bean-check 执行失败: %w", err)
		}
		if len(issues) > 0 {
			return fmt.Errorf("%w：%s", ErrSourceCheck, strings.Join(issues, "\n"))
		}
	}

	if _, err := s.Store.CompareAndBumpRevision(ctx, l.ID, expectedRevision); err != nil {
		return err
	}
	if err := s.snapshot(ctx, l, actor, "write_source_file", clean); err != nil {
		return err
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入源文件失败: %w", err)
	}
	return s.audit(ctx, l, actor, "write_source_file", clean)
}
