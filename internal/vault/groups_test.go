package vault

import (
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/tobischo/gokeepasslib/v3"
)

func ptr[T any](v T) *T { return &v }

func TestCreateRenameDeleteGroup(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if g.Name != "Work" || g.UUID == "" {
		t.Fatalf("group = %+v", g)
	}
	updated, err := db.UpdateGroup(g.UUID, GroupPatch{Name: ptr("Office")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Office" {
		t.Fatalf("name = %q", updated.Name)
	}
	groups, entries, err := db.DeleteGroup(g.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if groups != 1 || entries != 0 {
		t.Fatalf("counts = %d,%d", groups, entries)
	}
}

func TestGroupsListsFlatTree(t *testing.T) {
	db := newTestDB(t)
	parent, err := db.CreateGroup(GroupInput{Name: "Work", Notes: "note", IconID: 3})
	if err != nil {
		t.Fatal(err)
	}
	child, err := db.CreateGroup(GroupInput{Name: "Dev", ParentUUID: parent.UUID})
	if err != nil {
		t.Fatal(err)
	}

	byUUID := groupViews(db.Groups())
	got, ok := byUUID[parent.UUID]
	if !ok {
		t.Fatalf("parent %s missing from %+v", parent.UUID, byUUID)
	}
	if got.Name != "Work" || got.Notes != "note" || got.IconID != 3 || got.ParentUUID != "" {
		t.Fatalf("parent = %+v", got)
	}
	gotChild, ok := byUUID[child.UUID]
	if !ok {
		t.Fatalf("child %s missing", child.UUID)
	}
	if gotChild.ParentUUID != parent.UUID {
		t.Fatalf("child parent = %q", gotChild.ParentUUID)
	}
	for _, stamp := range []string{got.CreatedAt, got.ModifiedAt} {
		ts, err := time.Parse(time.RFC3339, stamp)
		if err != nil {
			t.Fatalf("timestamp %q: %v", stamp, err)
		}
		if ts.Location() != time.UTC {
			t.Fatalf("timestamp %q not UTC", stamp)
		}
	}
}

func TestGroupsListsRootGroupAndNilTimes(t *testing.T) {
	db := newTestDB(t)
	db.inner.Content.Root.Groups = append(db.inner.Content.Root.Groups, gokeepasslib.Group{Name: "NoTimes"})

	groups := db.Groups()
	if len(groups) != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[0].Name != "Root" || groups[0].ParentUUID != "" {
		t.Fatalf("root = %+v", groups[0])
	}
	if groups[1].Name != "NoTimes" || groups[1].CreatedAt != "" || groups[1].ModifiedAt != "" {
		t.Fatalf("nil times group = %+v", groups[1])
	}
}

func TestGroupsPersistAcrossReopen(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work", Notes: "note"})
	if err != nil {
		t.Fatal(err)
	}
	path := db.Path()
	db.Lock()
	reopened, err := Open(path, []byte("correct horse battery staple"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.Lock)

	got, ok := groupViews(reopened.Groups())[g.UUID]
	if !ok || got.Name != "Work" || got.Notes != "note" {
		t.Fatalf("reopened group = %+v", got)
	}
}

func TestUpdateGroupPartialPatch(t *testing.T) {
	db := newTestDB(t)
	parent, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := db.CreateGroup(GroupInput{Name: "Dev", Notes: "old", IconID: 1, ParentUUID: parent.UUID})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := db.UpdateGroup(child.UUID, GroupPatch{IconID: ptr(int64(9))})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Dev" || updated.Notes != "old" || updated.IconID != 9 {
		t.Fatalf("partial patch = %+v", updated)
	}
	if updated.ParentUUID != parent.UUID {
		t.Fatalf("parent = %q", updated.ParentUUID)
	}

	updated, err = db.UpdateGroup(child.UUID, GroupPatch{Notes: ptr("new")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Notes != "new" || updated.Name != "Dev" || updated.IconID != 9 {
		t.Fatalf("second patch = %+v", updated)
	}
}

func TestDeleteGroupRemovesDescendantsAndEntries(t *testing.T) {
	db := newTestDB(t)
	parent, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := db.CreateGroup(GroupInput{Name: "Dev", ParentUUID: parent.UUID})
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := db.CreateGroup(GroupInput{Name: "Infra", ParentUUID: child.UUID})
	if err != nil {
		t.Fatal(err)
	}
	_ = grandchild
	groupByName(t, db, "Work").Entries = append(groupByName(t, db, "Work").Entries, gokeepasslib.NewEntry())
	groupByName(t, db, "Dev").Entries = append(groupByName(t, db, "Dev").Entries, gokeepasslib.NewEntry(), gokeepasslib.NewEntry())

	groups, entries, err := db.DeleteGroup(parent.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if groups != 3 || entries != 3 {
		t.Fatalf("counts = %d,%d", groups, entries)
	}
	for _, g := range db.Groups() {
		if g.UUID == parent.UUID || g.UUID == child.UUID || g.UUID == grandchild.UUID {
			t.Fatalf("group %s survived deletion", g.UUID)
		}
	}
}

func TestGroupNotFound(t *testing.T) {
	db := newTestDB(t)
	unknown := "00112233445566778899aabbccddeeff"

	if _, err := db.UpdateGroup(unknown, GroupPatch{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown err = %v", err)
	}
	if _, err := db.UpdateGroup("not-a-uuid", GroupPatch{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update malformed err = %v", err)
	}
	if _, _, err := db.DeleteGroup(unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown err = %v", err)
	}
	if _, _, err := db.DeleteGroup("not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete malformed err = %v", err)
	}
	if _, err := db.CreateGroup(GroupInput{Name: "x", ParentUUID: "not-a-uuid"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create malformed parent err = %v", err)
	}
	if _, err := db.CreateGroup(GroupInput{Name: "x", ParentUUID: unknown}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create unknown parent err = %v", err)
	}
	if groups := db.Groups(); len(groups) != 1 {
		t.Fatalf("failed creates leaked groups: %+v", groups)
	}
}

func TestGroupSaveErrorsPropagate(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db.Path(), []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := db.CreateGroup(GroupInput{Name: "Other"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("create err = %v", err)
	}
	if _, err := db.UpdateGroup(g.UUID, GroupPatch{Name: ptr("Office")}); !errors.Is(err, ErrConflict) {
		t.Fatalf("update err = %v", err)
	}
	if _, _, err := db.DeleteGroup(g.UUID); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete err = %v", err)
	}
}

// tamper 制造外部修改，使后续 Save 返回 ErrConflict。
func tamper(t *testing.T, db *DB) {
	t.Helper()
	if err := os.WriteFile(db.Path(), []byte("external change"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, db *DB) []Group {
	t.Helper()
	return db.Groups()
}

func requireUnchanged(t *testing.T, db *DB, before []Group) {
	t.Helper()
	after := db.Groups()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("memory changed after failed save:\nbefore=%+v\nafter=%+v", before, after)
	}
}

func TestCreateGroupRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	parent, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, db)
	tamper(t, db)

	if _, err := db.CreateGroup(GroupInput{Name: "Top"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("root-level create err = %v", err)
	}
	requireUnchanged(t, db, before)

	if _, err := db.CreateGroup(GroupInput{Name: "Nested", ParentUUID: parent.UUID}); !errors.Is(err, ErrConflict) {
		t.Fatalf("nested create err = %v", err)
	}
	requireUnchanged(t, db, before)
}

func TestUpdateGroupRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work", Notes: "old", IconID: 7})
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, db)
	tamper(t, db)

	patch := GroupPatch{Name: ptr("Office"), Notes: ptr("new"), IconID: ptr(int64(2))}
	if _, err := db.UpdateGroup(g.UUID, patch); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	requireUnchanged(t, db, before)
}

func TestDeleteGroupRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	parent, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateGroup(GroupInput{Name: "Dev", ParentUUID: parent.UUID}); err != nil {
		t.Fatal(err)
	}
	groupByName(t, db, "Work").Entries = append(groupByName(t, db, "Work").Entries, gokeepasslib.NewEntry())
	groupByName(t, db, "Dev").Entries = append(groupByName(t, db, "Dev").Entries, gokeepasslib.NewEntry())
	before := snapshot(t, db)
	tamper(t, db)

	if _, _, err := db.DeleteGroup(parent.UUID); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	requireUnchanged(t, db, before)

	// 保存失败后再次尝试删除（文件仍被篡改），计数与状态保持一致。
	if _, _, err := db.DeleteGroup(parent.UUID); !errors.Is(err, ErrConflict) {
		t.Fatalf("second delete err = %v", err)
	}
	requireUnchanged(t, db, before)
}

func TestDeleteRootGroupRejected(t *testing.T) {
	db := newTestDB(t)
	rootUUID := db.Groups()[0].UUID
	before := snapshot(t, db)

	groups, entries, err := db.DeleteGroup(rootUUID)
	if !errors.Is(err, ErrRootGroup) {
		t.Fatalf("err = %v", err)
	}
	if groups != 0 || entries != 0 {
		t.Fatalf("counts = %d,%d", groups, entries)
	}
	requireUnchanged(t, db, before)
}

func groupViews(groups []Group) map[string]Group {
	out := make(map[string]Group, len(groups))
	for _, g := range groups {
		out[g.UUID] = g
	}
	return out
}

func groupByName(t *testing.T, db *DB, name string) *gokeepasslib.Group {
	t.Helper()
	var find func(groups []gokeepasslib.Group) *gokeepasslib.Group
	find = func(groups []gokeepasslib.Group) *gokeepasslib.Group {
		for i := range groups {
			if groups[i].Name == name {
				return &groups[i]
			}
			if g := find(groups[i].Groups); g != nil {
				return g
			}
		}
		return nil
	}
	g := find(db.inner.Content.Root.Groups)
	if g == nil {
		t.Fatalf("group %q not found", name)
	}
	return g
}
