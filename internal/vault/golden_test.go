package vault

import (
	"errors"
	"path/filepath"
	"testing"
)

// goldenPassword 是 gokeepasslib tests/ 下 example 样本的主密码
// （上游 shared_for_test.go 的 examplePassword 常量）。
const goldenPassword = "abcdefg12345678"

// TestGoldenOpenRead 对金样本逐一 Open 并断言字段读取完好。
// 样本均含 KeePass 附件（Hello world 二进制），checkCompatible 会拒绝
// 保存此类库，故此处只做读取断言，不做写回往返
// （见 testdata/README.md 的样本来源说明）。
func TestGoldenOpenRead(t *testing.T) {
	files, err := filepath.Glob("testdata/golden-kdbx4*.kdbx")
	if err != nil || len(files) == 0 {
		t.Fatal("no golden samples")
	}
	if len(files) != 3 {
		t.Fatalf("golden samples = %d, want 3", len(files))
	}
	for _, src := range files {
		t.Run(filepath.Base(src), func(t *testing.T) {
			db, err := Open(src, []byte(goldenPassword))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Lock()
			if got := len(db.Groups()); got != 8 {
				t.Fatalf("groups = %d, want 8", got)
			}
			sums, total := db.ListEntries(Query{})
			if total != 4 {
				t.Fatalf("entries = %d, want 4", total)
			}
			// protected 字段解密完好：密码与用户名都能按明文读出。
			sample := findSummary(t, sums, "Sample Entry")
			d, err := db.GetEntry(sample.UUID)
			if err != nil {
				t.Fatal(err)
			}
			if d.Password != "Password" || d.Username != "User Name" || d.Notes != "Notes" {
				t.Fatalf("entry detail = %+v", d)
			}
			second := findSummary(t, sums, "Sample Entry2")
			d2, err := db.GetEntry(second.UUID)
			if err != nil {
				t.Fatal(err)
			}
			if d2.Password != "AnotherPassword" || d2.Username != "test" {
				t.Fatalf("entry2 detail = %+v", d2)
			}
		})
	}
}

func findSummary(t *testing.T, sums []EntrySummary, title string) EntrySummary {
	t.Helper()
	for _, s := range sums {
		if s.Title == title {
			return s
		}
	}
	t.Fatalf("entry %q not found", title)
	return EntrySummary{}
}

// TestGoldenKDBX3Rejected 验证 KDBX 3.1 样本被明确拒绝。
func TestGoldenKDBX3Rejected(t *testing.T) {
	if _, err := Open("testdata/golden-kdbx31.kdbx", []byte(goldenPassword)); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("Open kdbx 3.1 err = %v, want ErrInvalidFormat", err)
	}
}
