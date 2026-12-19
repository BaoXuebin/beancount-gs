package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalSkill(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "balances")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	source := "---\nid: balances\nversion: 1.0.0\ndescription: 查看账户\noutput: calls\ntools: [query_accounts]\n---\n仅查询余额"
	path := filepath.Join(folder, "SKILL.md")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(source, "\n", "\r\n")), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.skills) != 4 || strings.Contains(r.catalog, "仅查询余额") {
		t.Fatal(r.catalog)
	}
	for _, id := range []string{"bookkeeping", "accounts", "query", "balances", "missing"} {
		skill, notes, err := r.Select(context.Background(), nil, []Message{{Role: "user", Content: "/" + id + " 查看账户"}}, "", 0, 0, RoutingState{})
		if err != nil || (id == "missing" && notes == "") || (id != "missing" && skill.ID != id) {
			t.Fatalf("%s: %v %s", id, err, notes)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Replace(source, "仅查询余额", "更新后的步骤", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	active, _, err := r.Snapshot(nil, map[string]bool{"query": false})
	if err != nil || active.skills["balances"].Instructions != "更新后的步骤" || active.skills["query"].ID != "" {
		t.Fatal("hot reload failed", err)
	}
	for _, bad := range []string{strings.Replace(source, "query_accounts", "create_transaction", 1), strings.Replace(source, "calls", "drafts", 1), strings.Replace(source, "balances", "query", 1), strings.Replace(source, "tools:", "tool:", 1)} {
		if err = os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = Load(dir); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if err = os.WriteFile(path, []byte(strings.Replace(source, "balances", "query", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(folder, filepath.Join(dir, "query")); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(dir); err == nil {
		t.Fatal("overrode built-in")
	}
}
