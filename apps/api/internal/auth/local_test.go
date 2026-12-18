package auth

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/beancount-gs/api/internal/db"
	httpapi "github.com/beancount-gs/api/internal/http"
	"github.com/beancount-gs/api/internal/security"
	"github.com/gin-gonic/gin"
)

func TestLocalAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := Handlers{Store: store, CookieName: "session", SessionTTL: time.Hour}
	r := gin.New()
	code, err := h.RegisterLocal(r.Group(""))
	if err != nil || code == "" {
		t.Fatal("missing setup code", err)
	}
	r.POST("/auth/logout", h.Logout)
	r.POST("/users", httpapi.RequireSession(store, h.CookieName), h.Accounts)
	var cookie string
	call := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			req.Header.Set("Cookie", "session="+cookie)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	status := call("GET", "/setup", "", 200).Body.String()
	if !strings.Contains(status, `"required":true`) || strings.Contains(status, code) {
		t.Fatal("invalid setup status")
	}
	login := `{"login":"admin","password":"correct test password"}`
	setup := `{"code":"` + code + `",` + login[1:]
	call("POST", "/setup", login, 403)
	call("POST", "/setup", strings.Replace(setup, "correct test password", "short", 1), 400)
	w := call("POST", "/setup", setup, 204)
	cookie = w.Result().Cookies()[0].Value
	u, err := store.UserBySession(ctx, security.HashToken(cookie))
	if err != nil || u.Login != "admin" {
		t.Fatal("missing admin", err)
	}
	if !u.IsAdmin {
		t.Fatal("missing administrator role")
	}
	call("POST", "/setup", setup, 409)
	member := `{"login":"member","password":"another test password"}`
	call("POST", "/users", member, 204)
	call("POST", "/users", member, 409)
	call("POST", "/auth/logout", "", 204)
	if _, err := store.UserBySession(ctx, security.HashToken(cookie)); err == nil {
		t.Fatal("session still valid")
	}
	call("POST", "/auth/local", `{"login":"admin","password":"wrong"}`, 401)
	call("POST", "/auth/local", login, 204)
	cookie = call("POST", "/auth/local", member, 204).Result().Cookies()[0].Value
	call("POST", "/users", login, 403)
	if code, err := h.RegisterLocal(gin.New().Group("")); err != nil || code != "" {
		t.Fatal("setup reopened")
	}
}

func TestExistingOwner(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(filepath.Join(t.TempDir(), "existing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	user, err := store.UpsertUser(ctx, "42", "alice", "", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Bootstrap(ctx, "unknown", []byte("hash"), true); err != db.ErrUnknownOwner {
		t.Fatal("unexpected owner", err)
	}
	id, err := store.Bootstrap(ctx, "alice", []byte("hash"), true)
	if err != nil || id != user.ID {
		t.Fatal("wrong user", err)
	}
}
