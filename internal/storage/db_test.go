package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMigrateCreatesSchema(t *testing.T) {
	db, e := Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&n); e != nil || n < 15 {
		t.Fatal(n, e)
	}
	if e = Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
}
func TestRestartRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	db, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('o','Yangquan',datetime('now'))`)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	db, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var name string
	if e = db.QueryRow(`SELECT name FROM organizations WHERE id='o'`).Scan(&name); e != nil || name != "Yangquan" {
		t.Fatal(name, e)
	}
}
