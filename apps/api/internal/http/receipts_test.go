package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/beancount-gs/api/internal/ai"
	"github.com/beancount-gs/api/internal/db"
	"github.com/beancount-gs/api/internal/ledger"
	"github.com/beancount-gs/api/internal/repository"
	"github.com/gin-gonic/gin"
)

func TestReceiptUpload(t *testing.T) {
	ctx := t.Context()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, err := store.UpsertUser(ctx, "1", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	l, err := store.CreateLedgerWithOwner(ctx, db.NewLedgerParams{ID: "demo", Name: "test", DataPath: t.TempDir(), OperatingCurrency: "CNY"}, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Expenses:Food", "Assets:Cash"} {
		if err := repository.AppendAccountDirective(l.DataPath, strings.Split(name, ":")[0], "2026-01-01 open "+name+" CNY"); err != nil {
			t.Fatal(err)
		}
	}
	const receipt = `{"single":true,"date":"2026-08-02","amount":"12.34","currency":"CNY","payee":"Cafe","narration":"拿铁咖啡","debit":"Expenses:Food","credit":"Assets:Cash"}`
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, receipt)
	}))
	defer model.Close()
	h := TransactionHandlers{Store: store, Service: &ledger.Service{Store: store, Engine: &txnFakeEngineWithText{}, AI: ai.NewClient(ai.Config{Provider: "compatible", BaseURL: model.URL, Model: "demo", APIKey: "test"})}}
	call := func(handler gin.HandlerFunc, auth bool, status int) string {
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		part, _ := form.CreateFormFile("file", "bill.txt")
		fmt.Fprint(part, "Cafe 12.34")
		if status == 204 || status == 409 {
			form.WriteField("receipt", receipt)
		}
		form.Close()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if auth {
			c.Set("user", &user)
		}
		c.Params = gin.Params{{Key: "ledger_id", Value: l.ID}, {Key: "receipt_id", Value: fmt.Sprintf("receipt-%x", sha256.Sum256([]byte("Cafe 12.34")))}}
		c.Request = httptest.NewRequest("POST", "/", &buf)
		c.Request.Header.Set("Content-Type", form.FormDataContentType())
		c.Request.Header.Set("If-Revision-Match", "0")
		handler(c)
		c.Writer.WriteHeaderNow()
		if w.Code != status {
			t.Fatalf("want %d got %d %s", status, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	var preview struct{ Receipt ledger.Receipt }
	if json.Unmarshal([]byte(call(h.RecognizeReceipt, true, 200)), &preview) != nil || preview.Receipt.Amount != "12.34" || preview.Receipt.Narration != "拿铁咖啡" {
		t.Fatal("incorrect preview")
	}
	call(h.SaveReceipt, true, 204)
	call(h.SaveReceipt, true, 409)
	call(h.DownloadReceipt, false, 401)
	if call(h.DownloadReceipt, true, 200) != "Cafe 12.34" {
		t.Fatal("file changed")
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set("user", &user)
	c.Params = gin.Params{{Key: "ledger_id", Value: l.ID}, {Key: "receipt_id", Value: fmt.Sprintf("receipt-%x", sha256.Sum256([]byte("Cafe 12.34")))}}
	c.Request = httptest.NewRequest("GET", "/?inline=1", nil)
	h.DownloadReceipt(c)
	c.Writer.WriteHeaderNow()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline;") {
		t.Fatalf("inline download failed: %d %q %q", w.Code, w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"))
	}
}
