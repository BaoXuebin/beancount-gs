package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/beancount-gs/api/internal/mcp"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioModelAndChat(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	u, err := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{ID: "demo", Name: "demo", DataPath: t.TempDir(), OperatingCurrency: "CNY"}, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("missing key")
		}
		if r.URL.Path == "/models" && r.Method == "GET" {
			fmt.Fprint(w, `{"data":[{"id":"z"},{"id":"a"},{"id":"a"}]}`)
			return
		}
		var payload struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			return
		}
		content := `{"calls":[{"tool":"query_stats","args":{"kind":"total","month":"2026-10"}}]}`
		if strings.Contains(payload.Messages[1].Content, "开户") {
			content = `{"accounts":[{"account":"Assets:Bank","currency":"CNY"},{"account":"Assets:Bank"}]}`
			if strings.Contains(payload.Messages[1].Content, "Assets:Cash") {
				content = `{"edits":[{"row":0,"set":{"account":"Assets:Bank"}}]}`
			}
		}
		if payload.Messages[0].Content == "Return only JSON." {
			content = `{"ok":true}`
		}
		if strings.Contains(payload.Messages[1].Content, "123.45") {
			content = `{"notes":"支出 123.45"}`
		}
		if strings.HasPrefix(payload.Messages[0].Content, "选择一个 Beanly Skill") {
			content = "{\"skill\":\"query\"}"
			if strings.Contains(payload.Messages[1].Content, "开户") {
				content = "{\"skill\":\"accounts\"}"
			}
		}
		system, input := payload.Messages[0].Content, payload.Messages[1].Content
		if strings.Contains(input, "午餐") {
			if strings.HasPrefix(system, "选择一个 Beanly Skill") {
				if strings.Contains(input, "ledgerAccounts") || strings.Contains(system, "query_stats") {
					t.Error("router received skill internals")
				}
				content = `{"skill":"bookkeeping"}`
			} else {
				if !strings.Contains(input, "\"defaultPayment\":\"Assets:Wallet\"") || strings.Contains(input, "其他商家") {
					t.Error("missing or unrelated preferences")
				}
				if !strings.Contains(system, "当前 Skill 为 bookkeeping") || !strings.Contains(input, "ledgerAccounts") || !strings.Contains(input, "Assets:Wallet") || strings.Contains(system, "query_stats") {
					t.Error("wrong skill context")
				}
				content = `{"drafts":[{"date":"2026-02-01","postings":[{"account":"Assets:Wallet","units":{"number":"-20","currency":"CNY"}},{"account":"Expenses:Food","units":{"number":"20","currency":"CNY"}}]}]}`
				if strings.Contains(input, "未知") {
					content = strings.ReplaceAll(content, "Assets:Wallet", "Assets:Unknown")
				}
			}
		}
		if strings.Contains(input, "越权") {
			content = `{"accounts":[{"account":"Assets:Bad"}],"calls":[{"tool":"query_accounts"}]}`
		}
		if strings.Contains(system, "当前 Skill 为 query") && (strings.Contains(input, "ledgerAccounts") || strings.Contains(input, "pendingAccounts")) {
			t.Error("unnecessary query context")
		}
		if strings.Contains(input, "修改第二笔") || strings.Contains(input, "继续调整") {
			if strings.HasPrefix(system, "选择一个 Beanly Skill") {
				if !strings.Contains(input, `"activeSkill":"bookkeeping"`) {
					t.Error("missing active skill")
				}
				content = `{"skill":"bookkeeping"}`
			} else if strings.Contains(input, "修改第二笔") {
				content = `{"edits":[{"row":2,"set":{"date":"2026-02-03"}}]}`
			} else {
				if !strings.Contains(input, `"focusRow":2`) || !strings.Contains(input, "2026-02-03") {
					t.Error("lost edit focus or current values")
				}
				content = `{"edits":[{"row":2,"set":{"postings":[{"account":"wallet","units":{"number":"-30","currency":"CNY"}},{"account":"Food","units":{"number":"30","currency":"CNY"}}]}}]}`
			}
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, content)
	}))
	defer model.Close()
	svc := &ledger.Service{AI: ai.NewClient(ai.Config{}), Store: store, Engine: &txnFakeEngineWithText{rows: []beancount.Row{{"account_type": "Expenses", "total": "123.45 CNY"}}}}
	h := AIHandlers{Store: store, Service: svc, MCP: mcp.New(store, svc, t.TempDir())}
	run := func(method, body string, handler gin.HandlerFunc, want int) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", &u)
		c.Params = gin.Params{{Key: "ledger_id", Value: l.ID}}
		c.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
		handler(c)
		if w.Code != want || strings.Contains(w.Body.String(), "test-secret") {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	cfg := fmt.Sprintf(`{"provider":"compatible","base_url":%q,"model":"demo","api_key":"test-secret"}`, model.URL)
	run("PUT", cfg, h.Settings, 403)
	run("POST", cfg, h.Models, 403)
	run("POST", cfg, h.TestModel, 403)
	u.IsAdmin = true
	run("POST", cfg, h.TestModel, 200)
	if svc.AI.Enabled() {
		t.Fatal("test changed model settings")
	}
	run("PUT", cfg, h.Settings, 200)
	svc.AI = ai.NewClient(ai.Config{})
	if err := h.LoadSettings(); err != nil {
		t.Fatal(err)
	}
	noKey := fmt.Sprintf(`{"provider":"compatible","base_url":%q}`, model.URL)
	if !strings.Contains(run("POST", noKey, h.Models, 200), `["a","z"]`) {
		t.Fatal("invalid model list")
	}
	run("POST", noKey, h.TestModel, 400)
	result := run("POST", `{"messages":[{"role":"user","content":"本月支出"}]}`, h.Chat, 200)
	if !strings.Contains(result, "支出 123.45") || !strings.Contains(result, `["Expenses","123.45"]`) {
		t.Fatal(result)
	}
	first := run("POST", `{"messages":[{"role":"user","content":"开户"}]}`, h.Chat, 200)
	if strings.Count(first, "Assets:Bank") != 1 || strings.Contains(first, "drafts") {
		t.Fatal(first)
	}
	next := run("POST", `{"messages":[{"role":"user","content":"继续开户"}],"accounts":[{"account":"Assets:Cash"}]}`, h.Chat, 200)
	if !strings.Contains(next, "Assets:Cash") || !strings.Contains(next, "Assets:Bank") {
		t.Fatal(next)
	}
	for _, name := range []string{"Assets:Wallet", "Expenses:Food"} {
		if err := repository.AppendAccountDirective(l.DataPath, strings.Split(name, ":")[0], "2026-01-01 open "+name+" CNY"); err != nil {
			t.Fatal(err)
		}
	}
	run("PUT", `{"learning":true,"payment":"Assets:Unknown","rules":[]}`, h.Memory, 400)
	run("PUT", `{"learning":true,"payment":"Assets:Wallet","rules":[{"keyword":"午餐","category":"Expenses:Food"},{"keyword":"其他商家","payment":"Assets:Wallet"}]}`, h.Memory, 200)
	if !strings.Contains(run("GET", "", h.Memory, 200), "其他商家") {
		t.Fatal("missing rule")
	}
	record := run("POST", `{"messages":[{"role":"user","content":"午餐20"}]}`, h.Chat, 200)
	if !strings.Contains(record, "Assets:Wallet") || !strings.Contains(record, "drafts") {
		t.Fatal(record)
	}
	var turn struct {
		Task   ledger.TaskState `json:"task"`
		Drafts []map[string]any `json:"drafts"`
	}
	if err := json.Unmarshal([]byte(record), &turn); err != nil {
		t.Fatal(err)
	}
	firstID := turn.Drafts[0]["id"]
	turn.Drafts = append(turn.Drafts, map[string]any{"id": "second", "date": "2026-02-01", "tags": []string{"Manual"}, "postings": turn.Drafts[0]["postings"]})
	for _, question := range []string{"修改第二笔", "继续调整"} {
		body, err := json.Marshal(gin.H{"messages": []gin.H{{"role": "user", "content": question}}, "task": turn.Task, "drafts": turn.Drafts})
		if err != nil {
			t.Fatal(err)
		}
		reply := run("POST", string(body), h.Chat, 200)
		turn.Drafts = nil
		if err := json.Unmarshal([]byte(reply), &turn); err != nil || len(turn.Drafts) != 2 || turn.Drafts[0]["id"] != firstID || turn.Drafts[1]["id"] != "second" || turn.Drafts[1]["date"] != "2026-02-03" || !strings.Contains(reply, "Manual") || turn.Task.Focus != "second" {
			t.Fatal(reply)
		}
		if question == "继续调整" && (!strings.Contains(reply, "-30") || !strings.Contains(reply, "-20") || strings.Count(reply, "Assets:Wallet") != 2) {
			t.Fatal(reply)
		}
	}
	invalid := run("POST", `{"messages":[{"role":"user","content":"/bookkeeping 未知午餐"}]}`, h.Chat, 200)
	if strings.Contains(invalid, "drafts") || !strings.Contains(invalid, "不存在") {
		t.Fatal(invalid)
	}
	mixed := run("POST", `{"messages":[{"role":"user","content":"/query 越权"}]}`, h.Chat, 200)
	if strings.Contains(mixed, "accounts") || strings.Contains(mixed, "panels") || !strings.Contains(mixed, "未执行") {
		t.Fatal(mixed)
	}
	if _, _, err := svc.AiRecord(ctx, l, "午餐20", u.ID); err != nil {
		t.Fatal(err)
	}
	if rows, _, err := svc.AiAccounts(ctx, l, "开户", u.ID); err != nil || len(rows) != 1 {
		t.Fatalf("legacy accounts: %v %v", rows, err)
	}
	current, err := store.GetLedgerForUser(ctx, l.ID, u.ID)
	if err != nil || current.Revision != l.Revision {
		t.Fatal("proposal must not write ledger")
	}
	for _, call := range []ledger.ToolCall{{Tool: "delete_transaction"}, {Tool: "query_stats", Args: map[string]string{"kind": "total", "ledger_id": "other"}}} {
		if _, err := h.MCP.ChatQuery(ctx, u, l.ID, call); err == nil {
			t.Error("expected refusal")
		}
	}
}
