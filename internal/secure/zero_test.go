package secure

import "testing"

func TestZero(t *testing.T) {
	b := []byte("secret")
	Zero(b)
	for _, c := range b {
		if c != 0 {
			t.Fatalf("not zeroed: %q", b)
		}
	}
}
