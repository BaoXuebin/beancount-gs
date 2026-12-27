package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/repository"
)

func TestCreateTransactionSnapshotsWhenEnabled(t *testing.T) {
	ctx, l, actor, svc := newTestLedger(t, "CNY")
	l.IsBak = true
	snapshotRoot := filepath.Join(t.TempDir(), "git-backups")
	svc.SnapshotRoot = snapshotRoot
	writeTestFile(t, filepath.Join(l.DataPath, "index.bean"), "option \"operating_currency\" \"CNY\"\ninclude \"includes.bean\"\n")
	writeTestFile(t, filepath.Join(l.DataPath, "includes.bean"), "include \"month/months.bean\"\n")
	writeTestFile(t, filepath.Join(l.DataPath, "month", "months.bean"), "")
	seedPostingAccounts(t, l)
	svc.Engine = &fakeEngine{rows: []beancount.Row{
		{"id": "txn-1", "date": "2026-08-02", "payee": "a", "narration": "b"},
	}}
	txn := Transaction{
		Date:      "2026-08-02",
		Payee:     "a",
		Narration: "b",
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-1.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "1.00", Currency: "CNY"}},
		},
	}
	if _, err := svc.Create(ctx, l, txn, 0, actor); err != nil {
		t.Fatalf("create: %v", err)
	}
	repoDir := filepath.Join(snapshotRoot, l.ID+".git")
	snapshots, err := repository.ListSnapshots(ctx, repoDir)
	if err != nil || len(snapshots) != 1 || !strings.Contains(snapshots[0].Message, "create_transaction") {
		t.Fatalf("expected pre-write snapshot: %v %+v", err, snapshots)
	}
	index, err := repository.ReadSnapshotFile(ctx, repoDir, snapshots[0].Hash, "index.bean")
	if err != nil || !strings.Contains(index, "operating_currency") {
		t.Fatalf("snapshot index.bean: %v %q", err, index)
	}
	if _, err := repository.ReadSnapshotFile(ctx, repoDir, snapshots[0].Hash, "month/2026-08.bean"); err == nil {
		t.Fatal("pre-write snapshot should not contain the new transaction file")
	}

	txn.Date = "2026-08-03"
	l.IsBak = false
	if _, err := svc.Create(ctx, l, txn, 1, actor); err != nil {
		t.Fatalf("create without backup: %v", err)
	}
	snapshots, err = repository.ListSnapshots(ctx, repoDir)
	if err != nil || len(snapshots) != 1 {
		t.Fatalf("disabled backup should not add snapshot: %v %+v", err, snapshots)
	}
	if _, err := os.Stat(filepath.Join(l.DataPath, "month", "2026-08.bean")); err != nil {
		t.Fatalf("transaction file missing: %v", err)
	}
}
