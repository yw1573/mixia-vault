package vault

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
)

func exportRecords(t *testing.T, db *DB, includePassword bool) [][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := db.ExportCSV(&buf, includePassword); err != nil {
		t.Fatalf("export: %v", err)
	}
	records, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatalf("parse exported csv: %v", err)
	}
	return records
}

func rowByTitle(t *testing.T, records [][]string, title string) []string {
	t.Helper()
	for _, rec := range records[1:] {
		if rec[0] == title {
			return rec
		}
	}
	t.Fatalf("row %q not found in %v", title, records)
	return nil
}

func TestExportCSVColumnsAndGroupPaths(t *testing.T) {
	db := newTestDB(t)
	rootUUID := db.Groups()[0].UUID
	if _, err := db.CreateEntry(EntryInput{GroupUUID: rootUUID, Title: "RootEntry", Password: "rootpw"}); err != nil {
		t.Fatal(err)
	}
	work, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	email, err := db.CreateGroup(GroupInput{ParentUUID: work.UUID, Name: "Email"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{
		GroupUUID: work.UUID,
		Title:     "GitHub",
		Username:  "alice",
		URL:       "https://github.com",
		Password:  "s3cret",
		Notes:     "work account",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{
		GroupUUID: email.UUID,
		Title:     "=SUM(A1)",
		Username:  "@user",
		URL:       "-url",
		Password:  "+pass",
		Notes:     "=note",
	}); err != nil {
		t.Fatal(err)
	}

	records := exportRecords(t, db, false)
	wantHeader := []string{"title", "username", "url", "password", "notes", "group"}
	if strings.Join(records[0], ",") != strings.Join(wantHeader, ",") {
		t.Fatalf("header = %v", records[0])
	}
	if got := rowByTitle(t, records, "RootEntry")[5]; got != "" {
		t.Fatalf("root group path = %q, want empty", got)
	}
	if got := rowByTitle(t, records, "GitHub")[5]; got != "Work" {
		t.Fatalf("work group path = %q", got)
	}
	if got := rowByTitle(t, records, "'=SUM(A1)")[5]; got != "Work/Email" {
		t.Fatalf("email group path = %q", got)
	}

	// 不含密码时 password 列必须为空。
	if got := rowByTitle(t, records, "GitHub")[3]; got != "" {
		t.Fatalf("password without flag = %q", got)
	}
	// 危险前缀统一加单引号。
	injected := rowByTitle(t, records, "'=SUM(A1)")
	if injected[1] != "'@user" || injected[2] != "'-url" || injected[4] != "'=note" {
		t.Fatalf("injection prefixes = %v", injected)
	}

	withPassword := exportRecords(t, db, true)
	if got := rowByTitle(t, withPassword, "GitHub")[3]; got != "s3cret" {
		t.Fatalf("password with flag = %q", got)
	}
	if got := rowByTitle(t, withPassword, "'=SUM(A1)")[3]; got != "'+pass" {
		t.Fatalf("injected password = %q", got)
	}
}

func TestCSVExportImportRoundTrip(t *testing.T) {
	src := newTestDB(t)
	work, err := src.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	email, err := src.CreateGroup(GroupInput{ParentUUID: work.UUID, Name: "Email"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.CreateEntry(EntryInput{GroupUUID: work.UUID, Title: "GitHub", Username: "alice", URL: "https://github.com", Password: "s3cret", Notes: "note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.CreateEntry(EntryInput{GroupUUID: email.UUID, Title: "Mail", Username: "bob", URL: "https://mail", Password: "mpw", Notes: "m"}); err != nil {
		t.Fatal(err)
	}
	rootUUID := src.Groups()[0].UUID
	if _, err := src.CreateEntry(EntryInput{GroupUUID: rootUUID, Title: "=cmd", Username: "+u", URL: "-url", Password: "@p", Notes: "=n"}); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := src.ExportCSV(&buf, true); err != nil {
		t.Fatal(err)
	}

	dst := newTestDB(t)
	result, err := dst.ImportCSV(bytes.NewReader(buf.Bytes()), CSVStrategySkip, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 3 || result.Skipped != 0 || result.CreatedGroups != 2 {
		t.Fatalf("result = %+v", result)
	}

	var roundTrip bytes.Buffer
	if err := dst.ExportCSV(&roundTrip, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), roundTrip.Bytes()) {
		t.Fatalf("round trip mismatch:\nsrc:\n%s\ndst:\n%s", buf.String(), roundTrip.String())
	}
}

func setupConflictDB(t *testing.T) (*DB, string, string) {
	t.Helper()
	db := newTestDB(t)
	work, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := db.CreateEntry(EntryInput{
		GroupUUID: work.UUID,
		Title:     "GitHub",
		Username:  "olduser",
		URL:       "https://old",
		Password:  "oldpass",
		Notes:     "oldnotes",
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, work.UUID, entry.UUID
}

const conflictCSV = "title,username,url,password,notes\ngithub,newuser,https://new,newpass,newnotes\n"

func TestImportCSVSkip(t *testing.T) {
	db, groupUUID, entryUUID := setupConflictDB(t)
	result, err := db.ImportCSV(strings.NewReader(conflictCSV), CSVStrategySkip, groupUUID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 0 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	got, err := db.GetEntry(entryUUID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Username != "olduser" || got.Password != "oldpass" || got.Notes != "oldnotes" || got.Title != "GitHub" {
		t.Fatalf("entry changed by skip: %+v", got)
	}
}

func TestImportCSVOverwrite(t *testing.T) {
	db, groupUUID, entryUUID := setupConflictDB(t)
	result, err := db.ImportCSV(strings.NewReader(conflictCSV), CSVStrategyOverwrite, groupUUID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 {
		t.Fatalf("result = %+v", result)
	}
	got, err := db.GetEntry(entryUUID)
	if err != nil {
		t.Fatal(err)
	}
	// 标题保持原样（冲突判定不区分大小写），其余字段被覆盖。
	if got.Title != "GitHub" || got.Username != "newuser" || got.URL != "https://new" || got.Password != "newpass" || got.Notes != "newnotes" {
		t.Fatalf("entry = %+v", got)
	}
	if list, total := db.ListEntries(Query{GroupUUID: groupUUID}); total != 1 || len(list) != 1 {
		t.Fatalf("entries = %+v total=%d", list, total)
	}
}

func TestImportCSVRename(t *testing.T) {
	db, groupUUID, _ := setupConflictDB(t)
	result, err := db.ImportCSV(strings.NewReader(conflictCSV), CSVStrategyRename, groupUUID)
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 {
		t.Fatalf("result = %+v", result)
	}
	list, total := db.ListEntries(Query{GroupUUID: groupUUID})
	if total != 2 {
		t.Fatalf("total = %d, list = %+v", total, list)
	}
	titles := map[string]bool{}
	for _, e := range list {
		titles[e.Title] = true
	}
	if !titles["GitHub"] || !titles["github (2)"] {
		t.Fatalf("titles = %v", titles)
	}
}

func TestImportCSVGroupColumnCreatesGroups(t *testing.T) {
	db := newTestDB(t)
	const data = "title,username,url,password,notes,group\n" +
		"Mail,alice,https://mail,mpw,mnote,Work/Email\n" +
		"Chat,bob,https://chat,cpw,cnote,Work\n" +
		"Home,carol,https://home,hpw,hnote,\n"
	result, err := db.ImportCSV(strings.NewReader(data), CSVStrategySkip, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 3 || result.CreatedGroups != 2 {
		t.Fatalf("result = %+v", result)
	}
	groups := db.Groups()
	var work, email *Group
	for i := range groups {
		switch groups[i].Name {
		case "Work":
			work = &groups[i]
		case "Email":
			email = &groups[i]
		}
	}
	if work == nil || email == nil {
		t.Fatalf("groups = %+v", groups)
	}
	if email.ParentUUID != work.UUID {
		t.Fatalf("email parent = %q, want %q", email.ParentUUID, work.UUID)
	}
	if list, total := db.ListEntries(Query{GroupUUID: email.UUID}); total != 1 || list[0].Title != "Mail" {
		t.Fatalf("email entries = %+v", list)
	}

	// 再导入一次：同名条目全部跳过，且不重复建组。
	again, err := db.ImportCSV(strings.NewReader(data), CSVStrategySkip, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Imported != 0 || again.Skipped != 3 || again.CreatedGroups != 0 {
		t.Fatalf("second import = %+v", again)
	}
}

func TestImportCSVEmptyTitleSkipped(t *testing.T) {
	db := newTestDB(t)
	const data = "title,username\n  ,ghost\nReal,alice\n"
	result, err := db.ImportCSV(strings.NewReader(data), CSVStrategySkip, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	if _, total := db.ListEntries(Query{Text: "real"}); total != 1 {
		t.Fatalf("total = %d", total)
	}
}

func TestImportCSVHeaderAliasesAndBOM(t *testing.T) {
	db := newTestDB(t)
	header := append([]byte{0xEF, 0xBB, 0xBF}, []byte("标题,用户名,网址,密码,备注,分组\n邮件,alice,https://mail,secret,note,Work/Email\n")...)
	result, err := db.ImportCSV(bytes.NewReader(header), CSVStrategySkip, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.CreatedGroups != 2 {
		t.Fatalf("result = %+v", result)
	}
	entries, _ := db.ListEntries(Query{Text: "邮件"})
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	detail, err := db.GetEntry(entries[0].UUID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Username != "alice" || detail.URL != "https://mail" || detail.Password != "secret" || detail.Notes != "note" {
		t.Fatalf("detail = %+v", detail)
	}
}

func TestImportCSVErrors(t *testing.T) {
	db := newTestDB(t)
	if _, err := db.ImportCSV(strings.NewReader(""), CSVStrategySkip, ""); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("empty err = %v", err)
	}
	if _, err := db.ImportCSV(strings.NewReader("title\n\"unterminated\n"), CSVStrategySkip, ""); !errors.Is(err, ErrInvalidCSV) {
		t.Fatalf("malformed err = %v", err)
	}
	if _, err := db.ImportCSV(strings.NewReader("title\nx\n"), "bogus", ""); !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("strategy err = %v", err)
	}
	if _, err := db.ImportCSV(strings.NewReader("title\nx\n"), CSVStrategySkip, "not-a-uuid"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("group err = %v", err)
	}
	if _, err := db.ImportCSV(strings.NewReader("title\nx\n"), CSVStrategySkip, "00112233445566778899aabbccddeeff"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing group err = %v", err)
	}
}

func TestImportCSVTooLarge(t *testing.T) {
	db := newTestDB(t)
	big := strings.NewReader(strings.Repeat("a", MaxCSVImportBytes+1))
	if _, err := db.ImportCSV(big, CSVStrategySkip, ""); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestExportCSVEmptyVault(t *testing.T) {
	db := newTestDB(t)
	records := exportRecords(t, db, true)
	if len(records) != 1 {
		t.Fatalf("records = %v", records)
	}
	if strings.Join(records[0], ",") != csvHeader {
		t.Fatalf("header = %v", records[0])
	}
}
