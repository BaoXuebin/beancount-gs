package ledger

import (
	"context"
	"errors"
	"github.com/beancount-gs/api/internal/repository"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/db"
	"github.com/google/uuid"
)

type fakeEngine struct {
	rows      []beancount.Row
	err       error
	printText string
}

func (f *fakeEngine) QueryCSV(_ context.Context, _, _ string) ([]beancount.Row, error) {
	return f.rows, f.err
}
func (f *fakeEngine) Print(_ context.Context, _, _ string) (string, error) { return f.printText, nil }
func (f *fakeEngine) Check(_ context.Context, _ string) ([]string, error)  { return nil, nil }

func TestGroupTransactions(t *testing.T) {
	rows := []beancount.Row{
		{"id": "txn-1", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购",
			"tags": "('Food', 'Family')", "account": "Expenses:Food", "number": "-120.00", "currency": "CNY",
			"cost_number": "", "cost_currency": "", "cost_date": "", "price": ""},
		{"id": "txn-1", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购",
			"tags": "('Food', 'Family')", "account": "Assets:Cash", "number": "120.00", "currency": "CNY",
			"cost_number": "5.61", "cost_currency": "CNY", "cost_date": "2026-08-02", "price": "7.1850 USD"},
	}
	txns := groupTransactions(rows)
	if len(txns) != 1 {
		t.Fatalf("expected 1 transaction, got %d", len(txns))
	}
	txn := txns[0]
	if len(txn.Postings) != 2 {
		t.Fatalf("expected 2 postings, got %d", len(txn.Postings))
	}
	if len(txn.Tags) != 2 || txn.Tags[0] != "Food" {
		t.Fatalf("tags parse failed: %v", txn.Tags)
	}
	if txn.Postings[1].Cost == nil || txn.Postings[1].Cost.Number != "5.61" {
		t.Fatalf("cost parse failed: %+v", txn.Postings[1].Cost)
	}
	if txn.Postings[1].Price == nil || txn.Postings[1].Price.Number != "7.1850" {
		t.Fatalf("price parse failed: %+v", txn.Postings[1].Price)
	}
}

func TestValidate(t *testing.T) {
	balanced := Transaction{
		Date: "2026-08-02",
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-120.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "120.00", Currency: "CNY"}},
		},
	}
	if err := Validate(balanced); err != nil {
		t.Fatalf("balanced should pass: %v", err)
	}
	unbalanced := balanced
	unbalanced.Postings[1].Units.Number = "100.00"
	if !errors.Is(Validate(unbalanced), ErrNotBalanced) {
		t.Fatal("unbalanced should fail")
	}
	short := balanced
	short.Postings = short.Postings[:1]
	if !errors.Is(Validate(short), ErrNoPostings) {
		t.Fatal("single posting should fail")
	}
}

func TestBuildBeanText(t *testing.T) {
	txn := Transaction{
		Date:      "2026-08-02",
		Payee:     "Starbucks",
		Narration: "咖啡",
		Tags:      []string{"Daily"},
		Postings: []Posting{
			{Account: "Expenses:Food:Coffee", Units: &Amount{Number: "-38.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "38.00", Currency: "CNY"}},
		},
	}
	text, prices, err := BuildBeanText(txn, "CNY")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`2026-08-02 * "Starbucks" "咖啡" #Daily`,
		"  Expenses:Food:Coffee  -38.00 CNY",
		"  Assets:Cash  38.00 CNY",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("bean text missing %q:\n%s", want, text)
		}
	}
	if len(prices) != 0 {
		t.Fatalf("CNY txn should not produce price lines: %v", prices)
	}

	// 外币 + 汇率
	foreign := Transaction{
		Date:  "2026-08-02",
		Payee: "Apple",
		Postings: []Posting{
			{Account: "Assets:Stock", Units: &Amount{Number: "10", Currency: "USD"}, Price: &Amount{Number: "7.185", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "-71.85", Currency: "CNY"}},
		},
	}
	text, prices, err = BuildBeanText(foreign, "CNY")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, " @ 7.185 CNY") {
		t.Errorf("price not rendered:\n%s", text)
	}
	if len(prices) != 1 || !strings.Contains(prices[0], "2026-08-02 price USD 7.185 CNY") {
		t.Fatalf("price lines unexpected: %v", prices)
	}
}

func TestCreateWritesMonthFile(t *testing.T) {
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
	ledgerRow, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: uuid.NewString(), Name: "家庭账本",
		DataPath: dataPath, OperatingCurrency: "CNY",
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}

	seedPostingAccounts(t, ledgerRow)
	svc := &Service{
		Store: store,
		Engine: &fakeEngine{rows: []beancount.Row{
			{"id": "txn-abc", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购"},
		}},
		Now: time.Now,
	}
	created, err := svc.Create(ctx, ledgerRow, Transaction{
		Date:      "2026-08-02",
		Payee:     "盒马鲜生",
		Narration: "日常采购",
		Tags:      []string{"Food"},
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-120.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "120.00", Currency: "CNY"}},
		},
	}, 0, Actor{UserID: user.ID, Login: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "txn-abc" {
		t.Fatalf("unexpected created id: %s", created.ID)
	}
	content, err := os.ReadFile(filepath.Join(dataPath, "month", "2026-08.bean"))
	if err != nil {
		t.Fatalf("month file missing: %v", err)
	}
	if !strings.Contains(string(content), "2026-08-02 * \"盒马鲜生\" \"日常采购\" #Food") {
		t.Fatalf("month file content wrong:\n%s", content)
	}
	got, err := store.GetLedger(ctx, ledgerRow.ID)
	if err != nil || got.Revision != 1 {
		t.Fatalf("revision should be 1: %v %+v", err, got)
	}
	logs, err := store.ListAuditLogs(ctx, ledgerRow.ID, 10)
	if err != nil || len(logs) != 1 || logs[0].Action != "create_transaction" {
		t.Fatalf("audit log missing: %v %+v", err, logs)
	}
}

func TestStaleRevisionFails(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, _ := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	ledgerRow, _ := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: uuid.NewString(), Name: "账本",
		DataPath: filepath.Join(t.TempDir(), "ledger"), OperatingCurrency: "CNY",
	}, user.ID)
	seedPostingAccounts(t, ledgerRow)
	svc := &Service{Store: store, Engine: &fakeEngine{}, Now: time.Now}
	txn := Transaction{
		Date: "2026-08-02",
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-10", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "10", Currency: "CNY"}},
		},
	}
	if _, err := svc.Create(ctx, ledgerRow, txn, 5, Actor{UserID: user.ID}); !errors.Is(err, db.ErrRevisionConflict) {
		t.Fatalf("stale revision should conflict, got %v", err)
	}
}

func TestUpdateAndDelete(t *testing.T) {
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
	ledgerRow, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: uuid.NewString(), Name: "家庭账本",
		DataPath: dataPath, OperatingCurrency: "CNY",
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	actor := Actor{UserID: user.ID, Login: "alice"}

	txn1 := Transaction{
		Date: "2026-08-02", Payee: "盒马鲜生", Narration: "日常采购",
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-120.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "120.00", Currency: "CNY"}},
		},
	}
	rows := []beancount.Row{
		{"id": "txn-abc", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购",
			"account": "Expenses:Food", "number": "-120.00", "currency": "CNY",
			"cost_number": "", "cost_currency": "", "cost_date": "", "price": ""},
		{"id": "txn-abc", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购",
			"account": "Assets:Cash", "number": "120.00", "currency": "CNY",
			"cost_number": "", "cost_currency": "", "cost_date": "", "price": ""},
	}
	engine := &fakeEngine{rows: rows}
	seedPostingAccounts(t, ledgerRow)
	svc := &Service{Store: store, Engine: engine, Now: time.Now}
	created, err := svc.Create(ctx, ledgerRow, txn1, 0, actor)
	if err != nil {
		t.Fatal(err)
	}
	text1, _, err := BuildBeanText(txn1, "CNY")
	if err != nil {
		t.Fatal(err)
	}

	// 更新
	txn2 := Transaction{
		Date: "2026-08-02", Payee: "盒马鲜生", Narration: "日常采购（修正）",
		Postings: []Posting{
			{Account: "Expenses:Food", Units: &Amount{Number: "-130.00", Currency: "CNY"}},
			{Account: "Assets:Cash", Units: &Amount{Number: "130.00", Currency: "CNY"}},
		},
	}
	text2, _, err := BuildBeanText(txn2, "CNY")
	if err != nil {
		t.Fatal(err)
	}
	engine.printText = text1
	engine.rows = append(engine.rows,
		beancount.Row{"id": "txn-def", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购（修正）",
			"account": "Expenses:Food", "number": "-130.00", "currency": "CNY",
			"cost_number": "", "cost_currency": "", "cost_date": "", "price": ""},
		beancount.Row{"id": "txn-def", "date": "2026-08-02", "payee": "盒马鲜生", "narration": "日常采购（修正）",
			"account": "Assets:Cash", "number": "130.00", "currency": "CNY",
			"cost_number": "", "cost_currency": "", "cost_date": "", "price": ""},
	)
	updated, err := svc.Update(ctx, ledgerRow, created.ID, txn2, 1, actor)
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.ID != "txn-def" {
		t.Fatalf("updated id mismatch: %s", updated.ID)
	}
	content, err := os.ReadFile(filepath.Join(dataPath, "month", "2026-08.bean"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "日常采购（修正）") || strings.Contains(string(content), "-120.00") {
		t.Fatalf("update not applied:\n%s", content)
	}

	// 删除
	engine.printText = text2
	if err := svc.Delete(ctx, ledgerRow, "txn-def", 2, actor); err != nil {
		t.Fatalf("delete: %v", err)
	}
	content, err = os.ReadFile(filepath.Join(dataPath, "month", "2026-08.bean"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "日常采购（修正）") {
		t.Fatalf("delete not applied:\n%s", content)
	}
	got, err := store.GetLedger(ctx, ledgerRow.ID)
	if err != nil || got.Revision != 3 {
		t.Fatalf("revision should be 3: %v %+v", err, got)
	}
}

func seedPostingAccounts(t *testing.T, ledgerRow db.Ledger) {
	t.Helper()
	for _, name := range []string{"Expenses:Food", "Assets:Cash"} {
		if err := repository.AppendAccountDirective(ledgerRow.DataPath, strings.Split(name, ":")[0], "2026-01-01 open "+name+" CNY"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPostingRules(t *testing.T) {
	l := db.Ledger{DataPath: t.TempDir()}
	seedPostingAccounts(t, l)
	if err := repository.AppendAccountDirective(l.DataPath, "Assets", "2026-06-01 close Assets:Cash"); err != nil {
		t.Fatal(err)
	}
	book, err := readBook(l.DataPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		date, account, currency, amount string
		want                            error
	}{
		{"2026-06-01", "Assets:Cash", "CNY", "-1", nil},
		{"2026-06-02", "Assets:Cash", "CNY", "-1", ErrPosting},
		{"2025-12-31", "Assets:Cash", "CNY", "-1", ErrPosting},
		{"2026-05-01", "Assets:Missing", "CNY", "-1", ErrPosting},
		{"2026-05-01", "Assets:Cash", "USD", "-1", ErrPosting},
		{"2026-05-01", "Assets:Cash", "CNY", "-0.99", ErrNotBalanced},
		{"2026-05-01", "Assets:Cash", "CNY", "1e4", ErrPosting},
	} {
		tx := Transaction{Date: tt.date, Postings: []Posting{{Account: "Expenses:Food", Units: &Amount{"1", tt.currency}}, {Account: tt.account, Units: &Amount{tt.amount, tt.currency}}}}
		if got := book.check(tx); !errors.Is(got, tt.want) {
			t.Errorf("%+v: %v", tt, got)
		}
		tx.Postings[1].Units.Currency = "USD"
		if err := Validate(tx); tt.currency == "CNY" && tt.amount == "-1" && !errors.Is(err, ErrNotBalanced) {
			t.Fatal("different currencies cancelled")
		}
	}
}
