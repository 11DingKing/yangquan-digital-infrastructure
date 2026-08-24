package clock

import (
	"testing"
	"time"
)

func TestFixed(t *testing.T) {
	at := time.Unix(3, 0)
	if !(Fixed{At: at}).Now().Equal(at) {
		t.Fatal("fixed")
	}
}
func TestReal(t *testing.T) {
	if (Real{}).Now().IsZero() {
		t.Fatal("real")
	}
}
