package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// GitSnapshot describes one committed ledger snapshot.
type GitSnapshot struct {
	Hash    string
	Message string
	Time    string
}

func gitEnv(extra []string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(key, "GIT_") {
			continue
		}
		env = append(env, item)
	}
	return append(env, extra...)
}

func gitCommand(ctx context.Context, repoDir, dir string, env []string, args ...string) *exec.Cmd {
	full := []string{
		"-c", "core.autocrlf=false",
		"-c", "core.safecrlf=false",
		"--git-dir=" + repoDir,
	}
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = gitEnv(env)
	return cmd
}

func ensureSnapshotRepo(ctx context.Context, repoDir string) error {
	if _, err := os.Stat(filepath.Join(repoDir, "HEAD")); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(repoDir), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "init", "--bare", repoDir)
	cmd.Env = gitEnv(nil)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("初始化快照仓库失败: %w: %s", err, strings.TrimSpace(string(out)))
	}
	cmd = exec.CommandContext(ctx, "git", "--git-dir="+repoDir, "symbolic-ref", "HEAD", "refs/heads/main")
	cmd.Env = gitEnv(nil)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("设置快照仓库分支失败: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func snapshotHead(ctx context.Context, repoDir string) (string, error) {
	cmd := gitCommand(ctx, repoDir, "", nil, "rev-parse", "--verify", "-q", "refs/heads/main")
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", nil
		}
		return "", fmt.Errorf("读取快照引用失败: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CommitSnapshot commits the current workTree into a bare Git repository without
// modifying the workTree. bak/ and .git/ are excluded.
func CommitSnapshot(ctx context.Context, repoDir, workTree, message string) error {
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return err
	}
	absWork, err := filepath.Abs(workTree)
	if err != nil {
		return err
	}
	if err := ensureSnapshotRepo(ctx, absRepo); err != nil {
		return err
	}
	indexDir, err := os.MkdirTemp("", "beanly-git-index-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(indexDir)
	indexFile := filepath.Join(indexDir, "index")
	env := []string{
		"GIT_WORK_TREE=" + absWork,
		"GIT_INDEX_FILE=" + indexFile,
		"GIT_AUTHOR_NAME=Beanly",
		"GIT_AUTHOR_EMAIL=beanly@local",
		"GIT_COMMITTER_NAME=Beanly",
		"GIT_COMMITTER_EMAIL=beanly@local",
	}
	run := func(args ...string) (string, error) {
		cmd := gitCommand(ctx, absRepo, absWork, env, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("git %s 失败: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := run("add", "-A", "--", ".", ":(exclude)bak", ":(exclude).git"); err != nil {
		return err
	}
	if strings.TrimSpace(message) == "" {
		message = "snapshot"
	}
	hooksPath := filepath.Join(indexDir, "hooks")
	if _, err := run("-c", "core.hooksPath="+hooksPath, "commit", "--allow-empty", "--no-verify", "--quiet", "-m", message); err != nil {
		return err
	}
	// Best-effort packing keeps the repository compact without blocking writes on failure.
	_ = gitCommand(ctx, absRepo, absWork, env, "gc", "--auto", "--quiet").Run()
	return nil
}

func ListSnapshots(ctx context.Context, repoDir string) ([]GitSnapshot, error) {
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(absRepo, "HEAD")); errors.Is(err, os.ErrNotExist) {
		return []GitSnapshot{}, nil
	} else if err != nil {
		return nil, err
	}
	head, err := snapshotHead(ctx, absRepo)
	if err != nil {
		return nil, err
	}
	if head == "" {
		return []GitSnapshot{}, nil
	}
	cmd := gitCommand(ctx, absRepo, "", nil, "log", "--format=%H%x1f%s%x1f%cI", "refs/heads/main")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("读取快照历史失败: %w", err)
	}
	snapshots := make([]GitSnapshot, 0)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.SplitN(line, "\x1f", 3)
		if len(fields) != 3 || fields[0] == "" {
			continue
		}
		snapshots = append(snapshots, GitSnapshot{Hash: fields[0], Message: fields[1], Time: fields[2]})
	}
	return snapshots, nil
}

func ReadSnapshotFile(ctx context.Context, repoDir, commit, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.Contains(rel, `\`) || strings.ContainsRune(rel, '\x00') {
		return "", fmt.Errorf("无效的快照路径")
	}
	clean := path.Clean(filepath.ToSlash(rel))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("无效的快照路径")
	}
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return "", err
	}
	cmd := gitCommand(ctx, absRepo, "", nil, "show", commit+":"+clean)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("读取快照文件失败: %w", err)
	}
	return string(out), nil
}
