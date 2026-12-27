package ledger

import (
	"context"

	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/google/uuid"
)

// TestReceiptIntegration 使用真实 bean-query 验证「写入 → 查询」全链路。
func TestReceiptIntegration(t *testing.T) {
	if _, err := exec.LookPath("bean-query"); err != nil {
		t.Skip("bean-query not installed")
	}
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, err := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(t.TempDir(), "ledger")
	if err := repository.InitLedgerFiles(dataPath, findTemplateDir(t), "2026-08-02", "CNY"); err != nil {
		t.Fatalf("init ledger files: %v", err)
	}
	ledgerRow, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: uuid.NewString(), Name: "家庭账本",
		DataPath: dataPath, OperatingCurrency: "CNY",
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"Expenses:Food", "Assets:Cash"} {
		if err := repository.AppendAccountDirective(ledgerRow.DataPath, strings.Split(name, ":")[0], "2026-01-01 open "+name+" CNY"); err != nil {
			t.Fatal(err)
		}
	}
	worker := beancount.NewWorker()
	defer worker.Close()
	svc := &Service{Store: store, Engine: worker}
	r := Receipt{Date: "2026-08-02", Payee: "Test", Narration: "水果玉米、鸡蛋等日用品", Amount: "12.34", Currency: "CNY", Debit: "Expenses:Food", Credit: "Assets:Cash"}
	actor := Actor{UserID: user.ID, Login: "alice"}
	f := ReceiptFile{[]byte("receipt"), ".txt"}
	if err := svc.SaveReceipt(ctx, ledgerRow, r, f, "", 0, actor); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveReceipt(ctx, ledgerRow, r, f, "", 1, actor); err != ErrReceiptExists {
		t.Fatal(err)
	}
	matches, err := svc.ReceiptMatches(ctx, ledgerRow, r)
	if err != nil || len(matches) != 1 || matches[0].Narration != r.Narration {
		t.Fatal(err, matches)
	}
	f.Data = []byte("second")
	if err := svc.SaveReceipt(ctx, ledgerRow, r, f, "", 1, actor); err != ErrReceiptMatch {
		t.Fatal(err)
	}
	if err := svc.SaveReceipt(ctx, ledgerRow, r, f, matches[0].ID, 1, actor); err != nil {
		t.Fatal(err)
	}
	problems, err := worker.Check(ctx, indexPath(ledgerRow))
	if err != nil || len(problems) > 0 {
		t.Fatal(err, problems)
	}
	matches, err = svc.ReceiptMatches(ctx, ledgerRow, r)
	if err != nil || len(matches) != 1 || len(matches[0].Links) != 2 {
		t.Fatal(err, matches)
	}
}
