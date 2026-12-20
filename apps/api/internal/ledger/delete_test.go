package ledger

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/beancount-gs/api/internal/db"
)

func TestDeleteLedgerRemovesFilesAndSnapshots(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, err := store.UpsertUser(ctx, "del-1", "deluser", "", "Del")
	if err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()
	dataPath := filepath.Join(dataRoot, "ledgers", "demo")
	if err := os.MkdirAll(filepath.Join(dataPath, "month"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataPath, "index.bean"), []byte("option \"operating_currency\" \"CNY\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: "demo", Name: "demo", DataPath: dataPath, OperatingCurrency: "CNY",
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapshotRoot := filepath.Join(t.TempDir(), "git")
	repoDir := filepath.Join(snapshotRoot, l.ID+".git")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: store, DataRoot: dataRoot, SnapshotRoot: snapshotRoot}

	if err := svc.DeleteLedger(ctx, l); err != nil {
		t.Fatalf("delete ledger: %v", err)
	}
	if _, err := store.GetLedger(ctx, l.ID); err == nil {
		t.Fatal("ledger row should be deleted")
	}
	if _, err := os.Stat(dataPath); !os.IsNotExist(err) {
		t.Fatalf("ledger data dir should be removed: %v", err)
	}
	if _, err := os.Stat(repoDir); !os.IsNotExist(err) {
		t.Fatalf("snapshot repo should be removed: %v", err)
	}
	if err := svc.DeleteLedger(ctx, l); err != ErrNotFound {
		t.Fatalf("second delete should be not found, got %v", err)
	}
}

func TestDeleteLedgerRejectsPathsOutsideDataRoot(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, err := store.UpsertUser(ctx, "del-2", "deluser2", "", "Del2")
	if err != nil {
		t.Fatal(err)
	}
	dataRoot := t.TempDir()
	outside := filepath.Join(t.TempDir(), "keep-me")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: "bad-path", Name: "bad", DataPath: outside, OperatingCurrency: "CNY",
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: store, DataRoot: dataRoot}

	if err := svc.DeleteLedger(ctx, l); err == nil {
		t.Fatal("expected path validation error")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside directory should be preserved: %v", err)
	}
	if _, err := store.GetLedger(ctx, l.ID); err != nil {
		t.Fatalf("rejected delete must keep ledger row: %v", err)
	}
}
