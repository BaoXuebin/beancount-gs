package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestUpgradeKeepsLedgerAccess(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	for _, migration := range migrations[:4] {
		if _, err := old.Exec(migration); err != nil {
			t.Fatal(err)
		}
	}
	_, err = old.Exec(`
	CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, applied_at TEXT);
	INSERT INTO schema_migrations(version) VALUES(4);
	INSERT INTO users(id,github_id,github_login,created_at) VALUES('a','1','alice','now'),('b','2','bob','now');
	INSERT INTO local_admin VALUES(1,'a',x'0102');
	INSERT INTO teams VALUES('t','home','a','now');
	INSERT INTO team_members VALUES('t','a','owner','active');
	INSERT INTO ledgers(id,team_id,name,data_path,revision,created_at) VALUES
	('l','t','book','data/teams/t/ledgers/l',17,'now'),('p','t','private','private',0,'now');
	INSERT INTO ledger_members VALUES('l','a','owner'),('l','b','viewer'),('p','b','owner');
	INSERT INTO account_types VALUES('l','Assets','assets');
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var count int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM sqlite_master WHERE name IN ('teams','team_members','local_admin'))+
		(SELECT count(*) FROM pragma_table_info('ledgers') WHERE name='team_id')+
		(SELECT count(*) FROM pragma_foreign_key_check)`).Scan(&count); err != nil || count != 0 {
		t.Fatal("obsolete schema or broken foreign keys", count, err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM account_types").Scan(&count); err != nil || count != 1 {
		t.Fatal("lost account types", err)
	}
	id, hash, err := s.Credentials(ctx, "alice")
	if err != nil || id != "a" || string(hash) != "\x01\x02" {
		t.Fatal("lost login", err)
	}
	l, err := s.GetLedgerForUser(ctx, "l", "b")
	if err != nil || l.DataPath != "data/teams/t/ledgers/l" || l.Role != "viewer" || l.Revision != 17 {
		t.Fatal("lost ledger", l, err)
	}
	if _, err = s.GetLedgerForUser(ctx, "p", "a"); err != sql.ErrNoRows {
		t.Fatal("admin gained private ledger", err)
	}
	if ok, err := s.AddAccount(ctx, "b", "bob", hash); !ok || err != nil {
		t.Fatal("enable bob", err)
	}
	if ok, err := s.AddAccount(ctx, "b", "bob", hash); ok || err != nil {
		t.Fatal("password overwritten", err)
	}
	if ok, err := s.SetMember(ctx, "l", "b", "bob", "editor"); ok || err != nil {
		t.Fatal("viewer elevated", err)
	}
	if ok, err := s.SetMember(ctx, "l", "a", "bob", "editor"); !ok || err != nil {
		t.Fatal("change role", err)
	}
	if ok, err := s.SetMember(ctx, "l", "a", "alice", "viewer"); ok || err != nil {
		t.Fatal("owner demoted", err)
	}
	if ok, err := s.RemoveMember(ctx, "l", "b", "a"); ok || err != nil {
		t.Fatal("owner removed", err)
	}
	if ok, err := s.RemoveMember(ctx, "l", "a", "b"); !ok || err != nil {
		t.Fatal("revoke", err)
	}
	if _, err = s.GetLedgerForUser(ctx, "l", "b"); err != sql.ErrNoRows {
		t.Fatal("still accessible", err)
	}
}
