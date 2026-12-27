package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitSnapshotLifecycle(t *testing.T) {
	ctx := context.Background()
	work := t.TempDir()
	if err := os.WriteFile(filepath.Join(work, "index.bean"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(work, "bak", "0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "bak", "0", "old.bean"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(t.TempDir(), "backups", "git", "ledger.git")
	if err := CommitSnapshot(ctx, repo, work, "alice create_transaction 2026-08-02"); err != nil {
		t.Fatalf("first snapshot: %v", err)
	}
	snapshots, err := ListSnapshots(ctx, repo)
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("list snapshots: %v %+v", err, snapshots)
	}
	if !strings.Contains(snapshots[0].Message, "create_transaction") || snapshots[0].Time == "" {
		t.Fatalf("unexpected snapshot metadata: %+v", snapshots[0])
	}
	content, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "index.bean")
	if err != nil || content != "v1\n" {
		t.Fatalf("snapshot content: %v %q", err, content)
	}
	if _, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "bak/0/old.bean"); err == nil {
		t.Fatal("bak directory should not be committed")
	}
	if _, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "../index.bean"); err == nil {
		t.Fatal("traversal path should be rejected")
	}

	if err := os.WriteFile(filepath.Join(work, "index.bean"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "new.bean"), []byte("added\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CommitSnapshot(ctx, repo, work, "alice update_transaction txn-1"); err != nil {
		t.Fatalf("second snapshot: %v", err)
	}
	snapshots, err = ListSnapshots(ctx, repo)
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("list snapshots after second: %v %+v", err, snapshots)
	}
	if !strings.Contains(snapshots[0].Message, "update_transaction") {
		t.Fatalf("latest snapshot should be second: %+v", snapshots[0])
	}
	if got, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "index.bean"); err != nil || got != "v2\n" {
		t.Fatalf("latest index content: %v %q", err, got)
	}
	if got, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "new.bean"); err != nil || got != "added\n" {
		t.Fatalf("new file missing: %v %q", err, got)
	}
	if got, err := ReadSnapshotFile(ctx, repo, snapshots[1].Hash, "index.bean"); err != nil || got != "v1\n" {
		t.Fatalf("old snapshot should remain: %v %q", err, got)
	}
	if _, err := os.Stat(filepath.Join(work, ".git")); !os.IsNotExist(err) {
		t.Fatal("work tree should not contain .git")
	}
}

func TestGitSnapshotRelativePaths(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx := context.Background()
	work := filepath.Join("data", "ledgers", "ledger-1")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "index.bean"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join("data", "backups", "git", "ledger-1.git")
	if err := CommitSnapshot(ctx, repo, work, "alice attach_receipt txn-1"); err != nil {
		t.Fatalf("relative path snapshot: %v", err)
	}
	snapshots, err := ListSnapshots(ctx, repo)
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("list snapshots: %v %+v", err, snapshots)
	}
	if got, err := ReadSnapshotFile(ctx, repo, snapshots[0].Hash, "index.bean"); err != nil || got != "v1\n" {
		t.Fatalf("read snapshot file: %v %q", err, got)
	}
}
