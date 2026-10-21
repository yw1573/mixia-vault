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

func TestSaveRejectsHistoryAttachments(t *testing.T) {
	db := newTestDB(t)
	g := &db.inner.Content.Root.Groups[0]
	e := gokeepasslib.NewEntry()
	old := gokeepasslib.NewEntry()
	old.Binaries = []gokeepasslib.BinaryReference{{}}
	e.Histories = []gokeepasslib.History{{Entries: []gokeepasslib.Entry{old}}}
	g.Entries = append(g.Entries, e)
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveRejectsInnerHeaderBinaries(t *testing.T) {
	db := newTestDB(t)
	if db.inner.Content.InnerHeader == nil {
		db.inner.Content.InnerHeader = &gokeepasslib.InnerHeader{}
	}
	db.inner.Content.InnerHeader.Binaries = make(gokeepasslib.Binaries, 1)
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveRejectsMetaBinaries(t *testing.T) {
	db := newTestDB(t)
	if db.inner.Content.Meta == nil {
		db.inner.Content.Meta = &gokeepasslib.MetaData{}
	}
	db.inner.Content.Meta.Binaries = make(gokeepasslib.Binaries, 1)
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
}

func TestSaveRejectsAttachmentsWithoutReplacingBackup(t *testing.T) {
	db := newTestDB(t)
	// 让本次保存产生与初始创建不同的内容，确保旧 .bak 与新内容可区分。
	db.inner.Content.Root.Groups[0].Name = "renamed"
	if err := db.Save(); err != nil {
		t.Fatal(err)
	}
	oldBak, err := os.ReadFile(db.Path() + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	g := &db.inner.Content.Root.Groups[0]
	e := gokeepasslib.NewEntry()
	e.Binaries = []gokeepasslib.BinaryReference{{}}
	g.Entries = append(g.Entries, e)
	if err := db.Save(); !errors.Is(err, ErrUnsupportedContent) {
		t.Fatalf("err = %v", err)
	}
	bak, err := os.ReadFile(db.Path() + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bak, oldBak) {
		t.Fatal("rejected save must not replace the backup")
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
