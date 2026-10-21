package vault

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

func testOptions() CreateOptions {
	return CreateOptions{Iterations: 1, MemoryBytes: 1 << 20, Parallelism: 1}
}

func TestCreateOpenSaveAndBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	password := []byte("correct horse battery staple")
	created, err := Create(path, password, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	fh := created.inner.Header.FileHeaders
	if !bytes.Equal(fh.CipherID, gokeepasslib.CipherAES) {
		t.Fatalf("cipher = %x", fh.CipherID)
	}
	if len(fh.EncryptionIV) != 16 {
		t.Fatalf("iv len = %d", len(fh.EncryptionIV))
	}
	if !bytes.Equal(fh.KdfParameters.UUID, gokeepasslib.KdfArgon2) {
		t.Fatalf("kdf = %x", fh.KdfParameters.UUID)
	}
	created.Lock()

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, password)
	if err != nil {
		t.Fatal(err)
	}
	if db == nil {
		t.Fatal("nil db")
	}
	if err := db.Save(); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if !bytes.Equal(bak, before) {
		t.Fatal("backup content mismatch")
	}
	base, err := computeBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if db.Baseline() != base {
		t.Fatal("baseline not updated after save")
	}
	reopened, err := Open(path, password)
	if err != nil {
		t.Fatalf("reopen after save: %v", err)
	}
	if reopened.Baseline() != base {
		t.Fatal("reopened baseline mismatch")
	}
	reopened.Lock()
	db.Lock()
}

func TestOpenWrongPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(path, []byte("correct horse battery staple"), testOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, []byte("wrong password")); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateKDBX41ChaCha20(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	opts := testOptions()
	opts.KDBXVersion = "4.1"
	opts.Cipher = "chacha20"
	if _, err := Create(path, []byte("correct horse battery staple"), opts); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, []byte("correct horse battery staple"))
	if err != nil {
		t.Fatal(err)
	}
	fh := db.inner.Header.FileHeaders
	if !bytes.Equal(fh.CipherID, gokeepasslib.CipherChaCha20) {
		t.Fatalf("cipher = %x", fh.CipherID)
	}
	if len(fh.EncryptionIV) != 12 {
		t.Fatalf("iv len = %d", len(fh.EncryptionIV))
	}
	db.Lock()
}

func TestSaveConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("correct horse battery staple"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.Save(); err != ErrConflict {
		t.Fatalf("err = %v", err)
	}
	db.Lock()
}

func TestCreateRejectsExistingVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(path, []byte("p"), testOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(path, []byte("p"), testOptions()); err != ErrVaultExists {
		t.Fatalf("err = %v", err)
	}
}

func TestCreateZeroOptionsUsesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("p"), CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fh := db.inner.Header.FileHeaders
	if fh.KdfParameters.Iterations != 3 {
		t.Fatalf("iterations = %d", fh.KdfParameters.Iterations)
	}
	if fh.KdfParameters.Memory != 64<<20 {
		t.Fatalf("memory = %d", fh.KdfParameters.Memory)
	}
	if fh.KdfParameters.Parallelism != 2 {
		t.Fatalf("parallelism = %d", fh.KdfParameters.Parallelism)
	}
	if !bytes.Equal(fh.CipherID, gokeepasslib.CipherAES) || len(fh.EncryptionIV) != 16 {
		t.Fatalf("cipher = %x, iv len = %d", fh.CipherID, len(fh.EncryptionIV))
	}
	db.Lock()
}

func TestCreateRejectsInvalidKDFParams(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CreateOptions)
	}{
		{"iterations too high", func(o *CreateOptions) { o.Iterations = 11 }},
		{"parallelism too high", func(o *CreateOptions) { o.Parallelism = 256 }},
		{"memory too small", func(o *CreateOptions) { o.MemoryBytes = 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := testOptions()
			tc.mutate(&opts)
			path := filepath.Join(t.TempDir(), "vault.kdbx")
			if _, err := Create(path, []byte("p"), opts); err != ErrInvalidKDFParams {
				t.Fatalf("err = %v", err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("vault file should not be created")
			}
		})
	}
}

func TestCreateRejectsTooLargeMemory(t *testing.T) {
	opts := testOptions()
	opts.MemoryBytes = 1 << 32
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(path, []byte("p"), opts); err != ErrInvalidKDFParams {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("vault file should not be created")
	}
}

func TestCreateRejectsInvalidOption(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*CreateOptions)
	}{
		{"unknown version", func(o *CreateOptions) { o.KDBXVersion = "4.2" }},
		{"unknown cipher", func(o *CreateOptions) { o.Cipher = "twofish" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := testOptions()
			tc.mutate(&opts)
			path := filepath.Join(t.TempDir(), "vault.kdbx")
			if _, err := Create(path, []byte("p"), opts); err != ErrInvalidOption {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestSaveAfterLockReturnsErrLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("p"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()
	if err := db.Save(); err != ErrLocked {
		t.Fatalf("err = %v", err)
	}
	db.Lock()
}

func TestOpenInvalidFormat(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"short", []byte{0x03, 0xD9, 0xA2}},
		{"junk", []byte("external change")},
		{"kdbx3", append(append([]byte{}, kdbxSignature()...), 0x00, 0x00, 0x03, 0x00)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vault.kdbx")
			if err := os.WriteFile(path, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(path, []byte("p")); err != ErrInvalidFormat {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestBaselinePathAndLockTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte("p"), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if db.Path() != path {
		t.Fatalf("path = %q", db.Path())
	}
	if db.Baseline().Size == 0 {
		t.Fatal("empty baseline")
	}
	db.Lock()
	db.Lock()
}

func TestDefaultCreateOptions(t *testing.T) {
	opts := DefaultCreateOptions()
	if opts.KDBXVersion != "4.0" || opts.Cipher != "aes256" {
		t.Fatalf("opts = %+v", opts)
	}
	if opts.Iterations == 0 || opts.MemoryBytes == 0 || opts.Parallelism == 0 {
		t.Fatalf("opts = %+v", opts)
	}
}

func TestWriteAtomicFailureKeepsOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	errBoom := errors.New("boom")
	err := writeAtomic(path, func(w io.Writer) error {
		if _, err := w.Write([]byte("partial")); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "original" {
		t.Fatalf("content = %q", data)
	}
}

func TestFormatTime(t *testing.T) {
	got := formatTime(time.Date(2026, 10, 21, 8, 0, 0, 0, time.FixedZone("CST", 8*3600)))
	if got != "2026-10-21T00:00:00Z" {
		t.Fatalf("got = %q", got)
	}
}
