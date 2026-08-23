package validation

import "testing"

func TestValidation(t *testing.T) {
	if Required("", "name") == nil || Required("x", "name") != nil {
		t.Fatal("required")
	}
	if Target("https://example.com") != nil || Target("bad") == nil {
		t.Fatal("target")
	}
}
