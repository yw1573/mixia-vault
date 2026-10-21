package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tobischo/gokeepasslib/v3"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	password := []byte("correct horse battery staple")
	if _, err := Create(path, password, testOptions()); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path, password)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Lock)
	return db
}

func TestSaveRejectsAttachments(t *testing.T) {
	db := newTestDB(t)
	g := &db.inner.Content.Root.Groups[0]
	e := gokeepasslib.NewEntry()
	e.Binaries = []gokeepasslib.BinaryReference{{}}
	g.Entries = append(g.Entries, e)
	before, err := os.ReadFile(db.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
	after, err := os.ReadFile(db.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("unsupported content must not be written")
	}
}

func TestSaveRejectsNestedGroupAttachments(t *testing.T) {
	db := newTestDB(t)
	parent := &db.inner.Content.Root.Groups[0]
	child := gokeepasslib.NewGroup()
	child.Name = "child"
	e := gokeepasslib.NewEntry()
	e.Binaries = []gokeepasslib.BinaryReference{{}}
	child.Entries = append(child.Entries, e)
	parent.Groups = append(parent.Groups, child)
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
}
