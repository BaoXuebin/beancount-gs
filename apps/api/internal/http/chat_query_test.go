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
				content = `{"accounts":[{"account":"Assets:Cash"},{"account":"Assets:Bank"}]}`
			}
		}
		if payload.Messages[0].Content == "Return only JSON." {
			content = `{"ok":true}`
		}
		if strings.Contains(payload.Messages[1].Content, "123.45") {
			content = `{"notes":"支出 123.45"}`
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
