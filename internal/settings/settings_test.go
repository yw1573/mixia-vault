package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	if got := Load(t.TempDir()); got.IdleTimeoutSeconds != DefaultIdleTimeoutSeconds {
		t.Fatalf("idle = %d, want %d", got.IdleTimeoutSeconds, DefaultIdleTimeoutSeconds)
	}
}

func TestLoadCorruptReturnsDefault(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "{not json")
	if got := Load(dir); got.IdleTimeoutSeconds != DefaultIdleTimeoutSeconds {
		t.Fatalf("idle = %d, want %d", got.IdleTimeoutSeconds, DefaultIdleTimeoutSeconds)
	}
}

func TestLoadOutOfRangeReturnsDefault(t *testing.T) {
	for _, n := range []int{0, 29, 86401} {
		dir := t.TempDir()
		writeFile(t, dir, `{"idleTimeoutSeconds":`+itoa(n)+`}`)
		if got := Load(dir); got.IdleTimeoutSeconds != DefaultIdleTimeoutSeconds {
			t.Fatalf("idle(%d) = %d, want default", n, got.IdleTimeoutSeconds)
		}
	}
}

func TestLoadBoundaries(t *testing.T) {
	for _, n := range []int{MinIdleTimeoutSeconds, 600, MaxIdleTimeoutSeconds} {
		dir := t.TempDir()
		writeFile(t, dir, `{"idleTimeoutSeconds":`+itoa(n)+`}`)
		if got := Load(dir); got.IdleTimeoutSeconds != n {
			t.Fatalf("idle = %d, want %d", got.IdleTimeoutSeconds, n)
		}
	}
}

func TestSaveThenLoad(t *testing.T) {
	dir := t.TempDir()
	if err := Save(dir, Settings{IdleTimeoutSeconds: 1234}); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir); got.IdleTimeoutSeconds != 1234 {
		t.Fatalf("idle = %d, want 1234", got.IdleTimeoutSeconds)
	}
}

func TestSaveRejectsOutOfRange(t *testing.T) {
	for _, n := range []int{29, 86401} {
		dir := t.TempDir()
		if err := Save(dir, Settings{IdleTimeoutSeconds: n}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("Save(%d) err = %v, want ErrInvalid", n, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "settings.json")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("settings.json should not exist after invalid save, err = %v", err)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}