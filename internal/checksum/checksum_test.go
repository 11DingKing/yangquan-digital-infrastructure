package checksum

import (
	"bytes"
	"testing"
)

func TestBytesAndReader(t *testing.T) {
	b := []byte("yangquan")
	a := Bytes(b)
	c, e := Reader(bytes.NewReader(b))
	if e != nil || a != c || len(a) != 64 {
		t.Fatal(a, c, e)
	}
}
