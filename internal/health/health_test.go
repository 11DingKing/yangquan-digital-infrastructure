package health

import (
	"context"
	"database/sql"
	_ "modernc.org/sqlite"
	"testing"
)

func TestReady(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e := (Checker{DB: db}).Ready(context.Background()); e != nil {
		t.Fatal(e)
	}
}
