package vault

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
)

func TestInspectRejectsArgon2id(t *testing.T) {
	data := append(kdbxSignature(), 0, 0, 4, 0)
	data = append(data, argon2idUUID...)
	if err := InspectKDBX(data); !errors.Is(err, ErrUnsupportedKDF) {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectRejectsArgon2idSpecUUID(t *testing.T) {
	// 规范字面量 9E298B19-56DB-4773-B23D-FC3EC6F0A1E6，独立于实现常量。
	specUUID := []byte{0x9E, 0x29, 0x8B, 0x19, 0x56, 0xDB, 0x47, 0x73, 0xB2, 0x3D, 0xFC, 0x3E, 0xC6, 0xF0, 0xA1, 0xE6}
	data := append(kdbxSignature(), 0, 0, 4, 0)
	data = append(data, specUUID...)
	if err := InspectKDBX(data); !errors.Is(err, ErrUnsupportedKDF) {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectAcceptsArgon2d(t *testing.T) {
	data := append(kdbxSignature(), 0, 0, 4, 0)
	data = append(data, gokeepasslib.KdfArgon2...)
	if err := InspectKDBX(data); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectRejectsKDBX3(t *testing.T) {
	data := append(kdbxSignature(), 0, 0, 3, 0)
	if err := InspectKDBX(data); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectRejectsInvalidFormat(t *testing.T) {
	cases := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"short", []byte{0x03, 0xD9, 0xA2}},
		{"junk", []byte("external change")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := InspectKDBX(tc.data); !errors.Is(err, ErrInvalidFormat) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestImportExportRoundTrip(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src.kdbx")
	password := []byte("correct horse battery staple")
	if _, err := Create(src, password, testOptions()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "dst.kdbx")
	if err := Import(dst, bytes.NewReader(raw), false); err != nil {
		t.Fatal(err)
	}
	db, err := Open(dst, password)
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()

	var out bytes.Buffer
	if err := Export(dst, &out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), raw) {
		t.Fatal("exported bytes differ from imported bytes")
	}
}

func TestImportRejectsExistingWithoutReplace(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(dst, []byte("password one"), testOptions()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "other.kdbx")
	if _, err := Create(src, []byte("password two"), testOptions()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := Import(dst, bytes.NewReader(raw), false); !errors.Is(err, ErrVaultExists) {
		t.Fatalf("err = %v", err)
	}
	after, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("existing vault was modified")
	}
}

func TestImportReplaceBacksUpAndOverwrites(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := Create(dst, []byte("password one"), testOptions()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "other.kdbx")
	if _, err := Create(src, []byte("password two"), testOptions()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := Import(dst, bytes.NewReader(raw), true); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(dst + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bak, before) {
		t.Fatal("backup does not hold the replaced vault")
	}
	after, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, raw) {
		t.Fatal("replaced vault differs from imported bytes")
	}
	db, err := Open(dst, []byte("password two"))
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()
}

func TestImportTooLarge(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "vault.kdbx")
	big := io.LimitReader(zeroReader{}, MaxImportBytes+1)
	if err := Import(dst, big, false); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("oversized import should not create a vault")
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestImportRejectsBadContentAndKeepsExisting(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"junk", []byte("external change"), ErrInvalidFormat},
		{"kdbx3", append(kdbxSignature(), 0, 0, 3, 0), ErrInvalidFormat},
		{"argon2id", append(append(kdbxSignature(), 0, 0, 4, 0), argon2idUUID...), ErrUnsupportedKDF},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "vault.kdbx")
			if _, err := Create(dst, []byte("password one"), testOptions()); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			if err := Import(dst, bytes.NewReader(tc.data), true); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v", err)
			}
			after, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatal("existing vault was modified by failed import")
			}
			if _, err := os.Stat(dst + ".bak"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("failed import should not create a backup")
			}
		})
	}
}

func TestExportMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.kdbx")
	var out bytes.Buffer
	if err := Export(path, &out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}
