package ledger

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/db"
)

func TestBookkeepingMemory(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	store, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { store.Close() }()
	owner, err := store.UpsertUser(ctx, "1", "alice", "", "")
	if err != nil {
		t.Fatal(err)
	}
	makeLedger := func(id string) db.Ledger {
		l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{ID: id, Name: id, DataPath: t.TempDir(), OperatingCurrency: "CNY"}, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		seedPostingAccounts(t, l)
		return l
	}
	l, other := makeLedger("home"), makeLedger("work")
	bob, err := store.UpsertUser(ctx, "2", "bob", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := store.AddAccount(ctx, bob.ID, "bob", []byte("test")); !ok || err != nil {
		t.Fatal(err)
	}
	if ok, err := store.SetMember(ctx, l.ID, owner.ID, "bob", "editor"); !ok || err != nil {
		t.Fatal(err)
	}
	engine := &fakeEngine{}
	svc := Service{Store: store, Engine: engine}
	actor := Actor{UserID: owner.ID, Login: owner.Login}
	txn := Transaction{Date: "2026-06-01", Payee: "Cafe", Narration: "早餐 私人备注", Postings: []Posting{
		{Account: "Assets:Cash", Units: &Amount{Number: "-15", Currency: "CNY"}},
		{Account: "Expenses:Food", Units: &Amount{Number: "15", Currency: "CNY"}},
	}}
	for i, id := range []string{"one", "two"} {
		engine.rows = []beancount.Row{{"id": id}}
		if _, err := svc.Create(ctx, l, txn, int64(i), actor); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := svc.Create(ctx, l, txn, 0, actor); err == nil {
				t.Fatal("expected stale revision")
			}
			if m, err := svc.Memory(ctx, l, owner.ID); err != nil || len(m.Learned) != 0 {
				t.Fatal("learned after one posting", err)
			}
		}
	}
	p := db.Preferences{Learning: true, Payment: "Assets:Cash", Rules: []db.MemoryRule{{Keyword: "通勤", Category: "Expenses:Food"}}}
	if err := svc.SaveMemory(ctx, l, owner.ID, p, false); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	svc.Store = store
	m, err := svc.Memory(ctx, l, owner.ID)
	if err != nil || len(m.Learned) != 3 || m.Payment != p.Payment {
		t.Fatal(m, err)
	}
	book, err := readBook(l.DataPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m.hints(book, txn.Date, "CAFE 18"))
	if !strings.Contains(string(raw), "cafe") || strings.Contains(string(raw), "早餐") || strings.Contains(string(raw), "通勤") || strings.Contains(string(raw), "私人备注") {
		t.Fatal(string(raw))
	}
	for _, pair := range [][2]string{{other.ID, owner.ID}, {l.ID, bob.ID}} {
		pref, samples, err := store.Preferences(ctx, pair[0], pair[1])
		if err != nil || len(samples) != 0 || pref.Payment != "" || len(pref.Rules) > 0 {
			t.Fatal("memory crossed scope", err)
		}
	}
	svc.learn(ctx, l, Actor{UserID: bob.ID}, "one", Transaction{})
	m, err = svc.Memory(ctx, l, owner.ID)
	if err != nil || len(m.Learned) > 0 {
		t.Fatal("deleted transaction still used", err)
	}
	p.Learning = false
	if err := svc.SaveMemory(ctx, l, owner.ID, p, true); err != nil {
		t.Fatal(err)
	}
	txn.ID = "three"
	svc.learn(ctx, l, actor, "", txn)
	pref, samples, err := store.Preferences(ctx, l.ID, owner.ID)
	if err != nil || len(samples) != 0 || pref.Payment != p.Payment || pref.Learning {
		t.Fatal("clear or pause failed", err)
	}
	p.Payment = "Assets:Missing"
	if err := svc.SaveMemory(ctx, l, owner.ID, p, false); err == nil {
		t.Fatal("accepted missing account")
	}
	txn.Postings[0].Units.Number = "15"
	txn.Postings[1].Units.Number = "-15"
	if expenseExample(txn) != nil {
		t.Fatal("learned from refund")
	}
}
