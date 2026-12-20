package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/beancount"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/gin-gonic/gin"
)

type featureCheckEngine struct {
	issues []string
	err    error
}

func (e *featureCheckEngine) QueryCSV(context.Context, string, string) ([]beancount.Row, error) {
	return nil, nil
}
func (e *featureCheckEngine) Print(context.Context, string, string) (string, error) { return "", nil }
func (e *featureCheckEngine) Check(context.Context, string) ([]string, error) {
	return e.issues, e.err
}

func newFeatureLedger(t *testing.T) (context.Context, *db.Store, db.User, db.Ledger) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	user, err := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(t.TempDir(), "ledger")
	if err := os.MkdirAll(dataPath, 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{
		ID: "demo", Name: "demo", DataPath: dataPath, OperatingCurrency: "CNY", IsBak: true,
	}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, store, user, l
}

func writeFeatureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEventsAPI(t *testing.T) {
	ctx, store, user, l := newFeatureLedger(t)
	svc := &ledger.Service{Store: store, Engine: &featureCheckEngine{}}
	h := EventHandlers{Store: store, Service: svc}
	call := func(method, body, rev string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", &user)
		c.Params = gin.Params{{Key: "ledger_id", Value: l.ID}}
		c.Request = httptest.NewRequest(method, "/events", strings.NewReader(body))
		if rev != "" {
			c.Request.Header.Set("If-Revision-Match", rev)
		}
		switch method {
		case http.MethodGet:
			h.List(c)
		case http.MethodPost:
			h.Create(c)
		case http.MethodDelete:
			h.Delete(c)
		}
		c.Writer.WriteHeaderNow()
		if w.Code != want {
			t.Fatalf("%s events: %d %s", method, w.Code, w.Body.String())
		}
		return w.Body.String()
	}

	call(http.MethodPost, `{"date":"2026-08-02","type":"工作","description":"入职新公司"}`, "0", http.StatusCreated)
	call(http.MethodPost, `{"date":"bad-date","type":"工作","description":"x"}`, "1", http.StatusUnprocessableEntity)
	call(http.MethodPost, `{"date":"2026-08-05","type":"生活","description":"搬家"}`, "1", http.StatusCreated)
	listed := call(http.MethodGet, "", "", http.StatusOK)
	var events []eventJSON
	if err := json.Unmarshal([]byte(listed), &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Date != "2026-08-05" || events[1].Description != "入职新公司" {
		t.Fatalf("unexpected events: %+v", events)
	}
	content, err := os.ReadFile(filepath.Join(l.DataPath, "event", "events.bean"))
	if err != nil || !strings.Contains(string(content), `event "生活" "搬家"`) {
		t.Fatalf("event file missing directive: %v %q", err, content)
	}
	call(http.MethodDelete, `{"date":"2026-08-02","type":"工作","description":"入职新公司"}`, "2", http.StatusNoContent)
	if got, _ := os.ReadFile(filepath.Join(l.DataPath, "event", "events.bean")); strings.Contains(string(got), "入职新公司") {
		t.Fatalf("event not deleted:\n%s", got)
	}
	call(http.MethodDelete, `{"date":"2026-08-02","type":"工作","description":"入职新公司"}`, "3", http.StatusNotFound)
	call(http.MethodPost, `{"date":"2026-08-06","type":"生活","description":"y"}`, "0", http.StatusConflict)
	if got, err := store.GetLedger(ctx, l.ID); err != nil || got.Revision != 3 {
		t.Fatalf("unexpected revision: %v %+v", err, got)
	}
	logs, err := store.ListAuditLogs(ctx, l.ID, 10)
	if err != nil || len(logs) != 3 {
		t.Fatalf("unexpected audit logs: %v %+v", err, logs)
	}
}

func TestSourceFilesAPI(t *testing.T) {
	ctx, store, user, l := newFeatureLedger(t)
	indexPath := filepath.Join(l.DataPath, "index.bean")
	monthPath := filepath.Join(l.DataPath, "month", "2026-08.bean")
	writeFeatureFile(t, indexPath, "option \"operating_currency\" \"CNY\"\n")
	writeFeatureFile(t, monthPath, "2026-08-01 * \"old\"\n")
	writeFeatureFile(t, filepath.Join(l.DataPath, ".beancount-gs", "currency.json"), "[]")
	writeFeatureFile(t, filepath.Join(l.DataPath, "bak", "0", "index.bean"), "old backup")

	engine := &featureCheckEngine{}
	snapshotRoot := filepath.Join(t.TempDir(), "git-backups")
	svc := &ledger.Service{Store: store, Engine: engine, SnapshotRoot: snapshotRoot}
	h := SourceFileHandlers{Store: store, Service: svc}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user", &user)
		c.Next()
	})
	router.GET("/ledgers/:ledger_id/source-files", h.List)
	router.GET("/ledgers/:ledger_id/source-files/*path", h.Get)
	router.PUT("/ledgers/:ledger_id/source-files/*path", h.Update)
	call := func(method, target, body, rev string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/ledgers/"+l.ID+target, strings.NewReader(body))
		if rev != "" {
			req.Header.Set("If-Revision-Match", rev)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, target, w.Code, w.Body.String())
		}
		return w
	}

	var files []string
	if err := json.Unmarshal(call(http.MethodGet, "/source-files", "", "", http.StatusOK).Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0] != "index.bean" || files[1] != "month/2026-08.bean" {
		t.Fatalf("unexpected source files: %+v", files)
	}
	fileTarget := "/source-files/" + url.PathEscape("month/2026-08.bean")
	if got := call(http.MethodGet, fileTarget, "", "", http.StatusOK).Body.String(); got != "2026-08-01 * \"old\"\n" {
		t.Fatalf("unexpected file content: %q", got)
	}

	updated := "2026-08-01 * \"new\"\n"
	call(http.MethodPut, fileTarget, updated, "0", http.StatusOK)
	if got, _ := os.ReadFile(monthPath); string(got) != updated {
		t.Fatalf("source file not updated: %q", got)
	}
	if got, err := store.GetLedger(ctx, l.ID); err != nil || got.Revision != 1 {
		t.Fatalf("revision not bumped: %v %+v", err, got)
	}
	repoDir := filepath.Join(snapshotRoot, l.ID+".git")
	snaps, err := repository.ListSnapshots(ctx, repoDir)
	if err != nil || len(snaps) != 1 || !strings.Contains(snaps[0].Message, "write_source_file") {
		t.Fatalf("missing git snapshot: %v %+v", err, snaps)
	}
	oldContent, err := repository.ReadSnapshotFile(ctx, repoDir, snaps[0].Hash, "month/2026-08.bean")
	if err != nil || oldContent != "2026-08-01 * \"old\"\n" {
		t.Fatalf("snapshot content wrong: %v %q", err, oldContent)
	}
	logs, err := store.ListAuditLogs(ctx, l.ID, 10)
	if err != nil || len(logs) != 1 || logs[0].Action != "write_source_file" || logs[0].Object != "month/2026-08.bean" {
		t.Fatalf("unexpected audit logs: %v %+v", err, logs)
	}

	engine.issues = []string{"syntax error"}
	call(http.MethodPut, fileTarget, "broken", "1", http.StatusUnprocessableEntity)
	engine.issues = nil
	if got, _ := os.ReadFile(monthPath); string(got) != updated {
		t.Fatalf("failed validation changed file: %q", got)
	}
	if got, err := store.GetLedger(ctx, l.ID); err != nil || got.Revision != 1 {
		t.Fatalf("failed validation changed revision: %v %+v", err, got)
	}
	call(http.MethodPut, fileTarget, "stale", "0", http.StatusConflict)
	call(http.MethodGet, "/source-files/"+url.PathEscape("month/missing.bean"), "", "", http.StatusNotFound)
	call(http.MethodPut, "/source-files/"+url.PathEscape("../secret.bean"), "x", "1", http.StatusUnprocessableEntity)
	call(http.MethodGet, "/source-files/"+url.PathEscape(".beancount-gs/currency.json"), "", "", http.StatusUnprocessableEntity)
}

func TestAuditLogsAPI(t *testing.T) {
	ctx, store, owner, l := newFeatureLedger(t)
	if err := store.InsertAuditLog(ctx, db.AuditParams{
		LedgerID: l.ID, UserID: owner.ID, Actor: owner.Login,
		Action: "create_transaction", Object: "2026-08-02",
		Detail: `{"date":"2026-08-02","narration":"午餐"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.InsertAuditLog(ctx, db.AuditParams{
		LedgerID: l.ID, UserID: owner.ID, Actor: owner.Login,
		Action: "add_event", Object: "搬家", Detail: "not-json",
	}); err != nil {
		t.Fatal(err)
	}
	h := AuditHandlers{Store: store}
	call := func(actor *db.User, query string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("user", actor)
		c.Request = httptest.NewRequest(http.MethodGet, "/audit-logs?"+query, nil)
		h.List(c)
		if w.Code != want {
			t.Fatalf("GET audit-logs?%s: %d %s", query, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	body := call(&owner, "ledger_id="+l.ID+"&limit=10", http.StatusOK)
	var logs []auditLogJSON
	if err := json.Unmarshal([]byte(body), &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 {
		t.Fatalf("unexpected logs: %+v", logs)
	}
	foundDetail, foundRaw := false, false
	for _, log := range logs {
		if log.Action == "create_transaction" && log.Detail["narration"] == "午餐" {
			foundDetail = true
		}
		if log.Action == "add_event" && log.Detail["message"] == "not-json" {
			foundRaw = true
		}
	}
	if !foundDetail || !foundRaw {
		t.Fatalf("detail parsing failed: %+v", logs)
	}

	if ok, err := store.AddAccount(ctx, "", "editor", []byte("hash")); !ok || err != nil {
		t.Fatalf("add editor: %v %v", ok, err)
	}
	editorID, _, err := store.Credentials(ctx, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := store.SetMember(ctx, l.ID, owner.ID, "editor", "editor"); !ok || err != nil {
		t.Fatalf("set member: %v %v", ok, err)
	}
	call(&db.User{ID: editorID, Login: "editor"}, "ledger_id="+l.ID, http.StatusForbidden)
	outsider, err := store.UpsertUser(ctx, "2", "bob", "", "Bob")
	if err != nil {
		t.Fatal(err)
	}
	call(&outsider, "ledger_id="+l.ID, http.StatusNotFound)
	call(&owner, "", http.StatusBadRequest)
}
