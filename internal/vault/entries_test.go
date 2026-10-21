package vault

import (
	"errors"
	"reflect"
	"testing"
)

func TestEntryCRUDAndSearch(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := db.CreateEntry(EntryInput{
		GroupUUID: g.UUID,
		Title:     "GitHub",
		Username:  "alice",
		URL:       "https://github.com",
		Password:  "s3cret",
		Notes:     "work account",
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.UUID == "" || e.Password != "s3cret" || e.Notes != "work account" {
		t.Fatalf("created = %+v", e)
	}
	list, total := db.ListEntries(Query{Text: "github"})
	if total != 1 || len(list) != 1 || list[0].Title != "GitHub" {
		t.Fatalf("list = %+v total=%d", list, total)
	}
	if list[0].UUID == "" || list[0].Username != "alice" || list[0].URL != "https://github.com" || list[0].GroupUUID != g.UUID {
		t.Fatalf("summary = %+v", list[0])
	}
	if list[0].CreatedAt == "" || list[0].ModifiedAt == "" {
		t.Fatalf("missing timestamps: %+v", list[0])
	}
	detail, err := db.GetEntry(e.UUID)
	if err != nil || detail.Password != "s3cret" || detail.Notes != "work account" {
		t.Fatalf("detail=%+v err=%v", detail, err)
	}
	newTitle := "GitHub Work"
	updated, err := db.UpdateEntry(e.UUID, EntryPatch{Title: &newTitle})
	if err != nil || updated.Title != newTitle {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if err := db.DeleteEntry(e.UUID); err != nil {
		t.Fatal(err)
	}
	if _, total := db.ListEntries(Query{}); total != 0 {
		t.Fatalf("total after delete = %d", total)
	}
}

func TestEntrySearchCaseInsensitiveAcrossFields(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "Mail", Username: "Bob", URL: "https://Example.COM", Password: "matchme", Notes: "matchme-note"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		text  string
		total int
	}{
		{"bob", 1},       // 用户名，大小写不敏感
		{"example", 1},   // URL，大小写不敏感
		{"matchme", 0},   // 密码绝不参与搜索
		{"matchme-note", 0}, // 备注绝不参与搜索
		{"nomatch", 0},
	}
	for _, tc := range cases {
		if _, total := db.ListEntries(Query{Text: tc.text}); total != tc.total {
			t.Fatalf("text=%q total=%d want %d", tc.text, total, tc.total)
		}
	}
}

func TestEntryListPaginationAndGroupFilter(t *testing.T) {
	db := newTestDB(t)
	g1, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	g2, err := db.CreateGroup(GroupInput{Name: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"A", "B", "C"} {
		if _, err := db.CreateEntry(EntryInput{GroupUUID: g1.UUID, Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: g2.UUID, Title: "D"}); err != nil {
		t.Fatal(err)
	}

	if list, total := db.ListEntries(Query{GroupUUID: g2.UUID}); total != 1 || len(list) != 1 || list[0].Title != "D" {
		t.Fatalf("group filter list=%+v total=%d", list, total)
	}
	// 默认分页 1/100。
	if list, total := db.ListEntries(Query{}); total != 4 || len(list) != 4 {
		t.Fatalf("default page list=%+v total=%d", list, total)
	}
	page1, total := db.ListEntries(Query{Page: 1, PageSize: 3})
	if total != 4 || len(page1) != 3 {
		t.Fatalf("page1 list=%+v total=%d", page1, total)
	}
	page2, total := db.ListEntries(Query{Page: 2, PageSize: 3})
	if total != 4 || len(page2) != 1 || page2[0].Title != "D" {
		t.Fatalf("page2 list=%+v total=%d", page2, total)
	}
	if list, _ := db.ListEntries(Query{Page: 3, PageSize: 3}); len(list) != 0 {
		t.Fatalf("page3 list=%+v", list)
	}
}

func TestEntryUpdateMigrateGroup(t *testing.T) {
	db := newTestDB(t)
	src, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	dst, err := db.CreateGroup(GroupInput{Name: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := db.CreateEntry(EntryInput{GroupUUID: src.UUID, Title: "MoveMe", Password: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := db.UpdateEntry(e.UUID, EntryPatch{GroupUUID: &dst.UUID})
	if err != nil {
		t.Fatal(err)
	}
	if updated.GroupUUID != dst.UUID || updated.Title != "MoveMe" || updated.Password != "p1" {
		t.Fatalf("migrated = %+v", updated)
	}
	if list, total := db.ListEntries(Query{GroupUUID: src.UUID}); total != 0 || len(list) != 0 {
		t.Fatalf("source group still holds entry: %+v", list)
	}
}

func TestEntryNotFound(t *testing.T) {
	db := newTestDB(t)
	unknown := "00112233445566778899aabbccddeeff"

	if _, err := db.GetEntry(unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get unknown err = %v", err)
	}
	if _, err := db.GetEntry("not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get malformed err = %v", err)
	}
	if _, err := db.UpdateEntry(unknown, EntryPatch{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown err = %v", err)
	}
	if err := db.DeleteEntry(unknown); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete unknown err = %v", err)
	}
	if err := db.DeleteEntry("not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete malformed err = %v", err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: unknown, Title: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create unknown group err = %v", err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: "not-a-uuid", Title: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create malformed group err = %v", err)
	}
	// 迁移到不存在的分组。
	keep, err := db.CreateEntry(EntryInput{GroupUUID: db.Groups()[0].UUID, Title: "Keep"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateEntry(keep.UUID, EntryPatch{GroupUUID: &unknown}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("migrate unknown err = %v", err)
	}
}

func entrySnapshot(t *testing.T, db *DB) []EntrySummary {
	t.Helper()
	list, _ := db.ListEntries(Query{})
	return list
}

func requireEntriesUnchanged(t *testing.T, db *DB, before []EntrySummary) {
	t.Helper()
	after := entrySnapshot(t, db)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("memory changed after failed save:\nbefore=%+v\nafter=%+v", before, after)
	}
}

func TestCreateEntryRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	before := entrySnapshot(t, db)
	tamper(t, db)

	if _, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "Ghost"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	requireEntriesUnchanged(t, db, before)
}

func TestUpdateEntryRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	src, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	dst, err := db.CreateGroup(GroupInput{Name: "Home"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := db.CreateEntry(EntryInput{GroupUUID: src.UUID, Title: "Keep", Username: "alice", Password: "p1", Notes: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	before := entrySnapshot(t, db)
	tamper(t, db)

	newTitle := "Changed"
	patch := EntryPatch{Title: &newTitle, GroupUUID: &dst.UUID, Password: ptr("p2")}
	if _, err := db.UpdateEntry(e.UUID, patch); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	requireEntriesUnchanged(t, db, before)
	// 详情字段（含密码、备注）同样必须回滚。
	d, err := db.GetEntry(e.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Keep" || d.Password != "p1" || d.Notes != "n1" || d.GroupUUID != src.UUID {
		t.Fatalf("detail not rolled back: %+v", d)
	}
}

func TestDeleteEntryRollbackOnSaveFailure(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "Survivor"}); err != nil {
		t.Fatal(err)
	}
	before := entrySnapshot(t, db)
	tamper(t, db)

	if err := db.DeleteEntry(before[0].UUID); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
	requireEntriesUnchanged(t, db, before)
}

// TestEntryPasswordRoundTripThroughFile 回归锚点：protected 值必须以密文
// 落盘且可正确重开读取（文件侧），Save 后内存保持明文（内存侧）。
func TestEntryPasswordRoundTripThroughFile(t *testing.T) {
	db := newTestDB(t)
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "GitHub", Password: "s3cret", Notes: "secret-note"})
	if err != nil {
		t.Fatal(err)
	}
	// Save 后内存仍为明文。
	if d, err := db.GetEntry(e.UUID); err != nil || d.Password != "s3cret" || d.Notes != "secret-note" {
		t.Fatalf("in-memory after save: detail=%+v err=%v", d, err)
	}

	path := db.Path()
	password := []byte("correct horse battery staple")
	db.Lock()
	reopened, err := Open(path, password)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.Lock)
	d, err := reopened.GetEntry(e.UUID)
	if err != nil || d.Password != "s3cret" || d.Notes != "secret-note" {
		t.Fatalf("reopened: detail=%+v err=%v", d, err)
	}

	// 改密码后再走一轮保存与重开。
	newPass := "new-pass-99"
	if _, err := reopened.UpdateEntry(e.UUID, EntryPatch{Password: &newPass}); err != nil {
		t.Fatal(err)
	}
	reopened.Lock()
	again, err := Open(path, password)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(again.Lock)
	d, err = again.GetEntry(e.UUID)
	if err != nil || d.Password != "new-pass-99" || d.Notes != "secret-note" {
		t.Fatalf("after update: detail=%+v err=%v", d, err)
	}
}
