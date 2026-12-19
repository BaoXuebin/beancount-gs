package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beancount-gs/api/internal/agent"
	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/gin-gonic/gin"
)

func TestSkillLifecycle(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	u, err := store.UpsertUser(ctx, "owner", "alice", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"home", "work"} {
		l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{ID: id, Name: id, DataPath: t.TempDir(), OperatingCurrency: "CNY"}, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Assets:Accumulated", "Expenses:Depreciation"} {
			if err := repository.AppendAccountDirective(l.DataPath, strings.Split(name, ":")[0], "2024-01-01 open "+name+" CNY"); err != nil {
				t.Fatal(err)
			}
		}
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if !strings.Contains(req.Messages[0].Content, "当前 Skill 为 depreciation") {
			t.Error("unexpected dispatch")
		}
		content := `{"allocation":{"asset":"电脑","cost":"10000","residual":"0","months":36,"start":"2024-01","currency":"CNY","expense":"Expenses:Depreciation","contra":"Assets:Accumulated","post_month":"2024-02"}}`
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, content)
	}))
	defer model.Close()
	base, err := agent.Load("")
	if err != nil {
		t.Fatal(err)
	}
	svc := &ledger.Service{Store: store, Skills: base, Now: func() time.Time { return time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC) }, Engine: &txnFakeEngineWithText{}, AI: ai.NewClient(ai.Config{Provider: "compatible", BaseURL: model.URL, Model: "demo", APIKey: "demo"})}
	h := AIHandlers{Store: store, Service: svc}
	run := func(id, method, skill string, data []byte, status int) string {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", &u)
		c.Params = gin.Params{{Key: "ledger_id", Value: id}, {Key: "skill_id", Value: skill}}
		c.Request = httptest.NewRequest(method, "/skills/"+skill, bytes.NewReader(data))
		if skill == "chat" {
			h.Chat(c)
		} else {
			h.Skills(c)
		}
		c.Writer.WriteHeaderNow()
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, skill, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	zip := []byte(run("home", "GET", "depreciation.zip", nil, 200))
	run("home", "POST", "", zip, 403)
	u.IsAdmin = true
	run("home", "POST", "", zip, 204)
	run("home", "POST", "", zip, 409)
	ask := func(id, msg string) string {
		return run(id, "POST", "chat", []byte(fmt.Sprintf(`{"messages":[{"role":"user","content":"/depreciation %s"}]}`, msg)), 200)
	}
	if !strings.Contains(ask("home", "电脑"), "未找到") {
		t.Fatal("installed enabled implicitly")
	}
	toggle := func(id string, v bool) { run("home", "PUT", id, []byte(fmt.Sprintf(`{"enabled":%t}`, v)), 204) }
	toggle("depreciation", true)
	if !strings.Contains(ask("work", "电脑"), "未找到") {
		t.Fatal("cross-ledger activation")
	}
	preview := ask("home", "预览电脑折旧")
	for _, part := range []string{"2024-02-29", "277.70", "10000.00", "panels"} {
		if !strings.Contains(preview, part) {
			t.Fatal(preview)
		}
	}
	if strings.Contains(preview, "drafts") {
		t.Fatal("preview generated posting")
	}
	posting := ask("home", "计提 2024-02")
	for _, part := range []string{"drafts", "Expenses:Depreciation", "-277.78", "2024-02-29"} {
		if !strings.Contains(posting, part) {
			t.Fatal(posting)
		}
	}
	toggle("depreciation", false)
	if !strings.Contains(ask("home", "电脑"), "未找到") {
		t.Fatal("disabled skill called")
	}
	toggle("depreciation", true)
	run("home", "DELETE", "depreciation", nil, 204)
	run("home", "DELETE", "bookkeeping", nil, 400)
	run("home", "POST", "", zip, 204)
	if !strings.Contains(ask("home", "电脑"), "未找到") {
		t.Fatal("stale activation")
	}
	l, err := store.GetLedgerForUser(ctx, "home", u.ID)
	if err != nil || l.Revision != 0 {
		t.Fatal("unexpected ledger write")
	}
}
