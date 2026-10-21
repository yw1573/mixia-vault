package users

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVaultPathStaysUnderDataDir(t *testing.T) {
	dir := t.TempDir()
	for _, uid := range []string{"u1", "../../etc", `..\..\windows`, "/abs/path"} {
		p, err := VaultPath(dir, uid)
		if err != nil {
			t.Fatal(err)
		}
		abs, _ := filepath.Abs(p)
		base, _ := filepath.Abs(dir)
		if !strings.HasPrefix(abs, base) {
			t.Fatalf("path escaped: %s", abs)
		}
	}
}

func TestVaultPathRejectsEmptyUID(t *testing.T) {
	if _, err := VaultPath(t.TempDir(), ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestHashIDIsStableHex(t *testing.T) {
	got := HashID("u1")
	if got != HashID("u1") {
		t.Fatal("HashID is not deterministic")
	}
	if len(got) != 64 {
		t.Fatalf("len = %d, want 64", len(got))
	}
	if _, err := hex.DecodeString(got); err != nil {
		t.Fatalf("not hex: %v", err)
	}
	if HashID("u1") == HashID("u2") {
		t.Fatal("distinct uid produced same hash")
	}
}

func TestVaultPathUsesHashDir(t *testing.T) {
	dir := t.TempDir()
	p, err := VaultPath(dir, "u1")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "users", HashID("u1"), "vault.kdbx")
	if p != want {
		t.Fatalf("path = %q, want %q", p, want)
	}
}

func TestEnsureUserDirCreatesPrivateDir(t *testing.T) {
	p, err := VaultPath(t.TempDir(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureUserDir(p); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Dir(p))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Fatalf("%s is not a directory", filepath.Dir(p))
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows does not report unix mode bits")
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Fatalf("mode = %o, want 700", mode)
	}
}

func TestEnsureUserDirIdempotent(t *testing.T) {
	p, err := VaultPath(t.TempDir(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureUserDir(p); err != nil {
		t.Fatal(err)
	}
	if err := EnsureUserDir(p); err != nil {
		t.Fatalf("second call: %v", err)
	}
}
