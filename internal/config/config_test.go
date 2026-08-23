package config

import (
	"os"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	os.Unsetenv("YANGQUAN_DB")
	os.Unsetenv("YANGQUAN_ADDR")
	os.Unsetenv("YANGQUAN_SESSION_TTL")
	c, e := Load()
	if e != nil || c.DatabasePath != "yangquan.db" || c.Address != ":8080" || c.SessionTTL != 12*time.Hour {
		t.Fatalf("%+v %v", c, e)
	}
}
func TestEnvironment(t *testing.T) {
	t.Setenv("YANGQUAN_DB", "/tmp/a.db")
	t.Setenv("YANGQUAN_ADDR", ":9090")
	t.Setenv("YANGQUAN_SESSION_TTL", "2h")
	c, e := Load()
	if e != nil || c.DatabasePath != "/tmp/a.db" || c.SessionTTL != 2*time.Hour {
		t.Fatal(c, e)
	}
}
func TestInvalidTTL(t *testing.T) {
	t.Setenv("YANGQUAN_SESSION_TTL", "bad")
	if _, e := Load(); e == nil {
		t.Fatal("accepted bad ttl")
	}
}
