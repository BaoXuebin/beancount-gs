package ledger

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTaskEdits(t *testing.T) {
	old := []aiTxnDraft{{ID: "a", Date: "2026-01-01", Payee: "小店"}, {ID: "b", Date: "2026-01-01", Payee: "小店", Tags: []string{"手工"}}}
	var plan ChatPlan
	if err := json.Unmarshal([]byte(`{"edits":[{"row":2,"set":{"date":"2026-02-02"}},{"row":1,"remove":true}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	if err := mergeChanges("drafts", &plan, old, nil); err != nil {
		t.Fatal(err)
	}
	if len(plan.Drafts) != 1 || plan.Task.Focus != "b" || plan.Drafts[0].Date != "2026-02-02" || plan.Drafts[0].Payee != "小店" || plan.Drafts[0].Tags[0] != "手工" {
		t.Fatalf("lost fields: %+v", plan)
	}
	for _, raw := range []string{
		`{"drafts":[]}`,
		`{"edits":[{"set":{"date":"2026-01-01"}}]}`,
		`{"edits":[{"row":3,"remove":true}]}`,
		`{"edits":[{"row":1,"remove":true},{"row":1,"set":{"payee":"A"}}]}`,
		`{"edits":[{"row":1,"set":{"id":"injected"}}]}`,
		`{"edits":[{"row":1,"remove":true}],"calls":[]}`,
	} {
		var p ChatPlan
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		if err := mergeChanges("drafts", &p, old, nil); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestResolveAccountSuffix(t *testing.T) {
	book := accountBook{
		"Assets:A:Cash": {{Kind: "open", Date: "2026-01-01", Currency: "CNY,USD"}},
		"Assets:B:Cash": {{Kind: "open", Date: "2026-02-01", Currency: "CNY"}, {Kind: "close", Date: "2026-03-01"}},
	}
	for _, tc := range []struct{ raw, date, currency, want string }{
		{"Cash", "2026-01-01", "CNY", "Assets:A:Cash"},
		{"cash", "2026-02-01", "USD", "Assets:A:Cash"},
		{"B:Cash", "2026-02-01", "CNY", "Assets:B:Cash"},
		{"Cash", "2026-03-02", "CNY", "Assets:A:Cash"},
		{"Assets:B:Cash", "2026-03-02", "CNY", ""},
		{"Missing:Cash", "2026-02-01", "CNY", ""},
	} {
		got, err := book.resolve(tc.raw, tc.date, tc.currency)
		if tc.want == "" && err == nil || tc.want != "" && (err != nil || got != tc.want) {
			t.Errorf("%+v: got %q %v", tc, got, err)
		}
	}
	_, err := book.resolve("Cash", "2026-03-01", "CNY")
	if err == nil || !strings.Contains(err.Error(), "Assets:A:Cash、Assets:B:Cash") {
		t.Fatal(err)
	}
}

func TestClarificationAcrossTasks(t *testing.T) {
	state := TaskState{}
	state.advance("bookkeeping", "drafts", "午餐 20", ChatPlan{Notes: "从哪个账户支付？"})
	for range 15 {
		state.advance("query", "calls", "本月呢", ChatPlan{Calls: []ToolCall{{Tool: "query_stats", Args: map[string]string{"month": "2026-02"}}}})
	}
	if state.Waiting["bookkeeping"][0] != "午餐 20" || state.Active != "query" {
		t.Fatal(state)
	}
	state.advance("bookkeeping", "drafts", "现金", ChatPlan{Drafts: []aiTxnDraft{{ID: "b"}}, Task: TaskState{Focus: "b"}})
	if len(state.Waiting) != 0 || state.Focus != "b" || state.Query[0].Args["month"] != "2026-02" {
		t.Fatal(state)
	}
}
