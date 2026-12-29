package vault

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

const restoreTestPassword = "correct horse battery staple"

// kdbx4HeaderEnd 按 KDBX4 头部字段帧定位头部结束位置（与 validateKDBX4Structure 同法）。
func kdbx4HeaderEnd(t *testing.T, data []byte) int {
	t.Helper()
	offset := 12
	for {
		if len(data)-offset < 5 {
			t.Fatalf("truncated header at %d", offset)
		}
		id := data[offset]
		length := int(binary.LittleEndian.Uint32(data[offset+1 : offset+5]))
		offset += 5 + length
		if id == 0 {
			return offset
		}
	}
}

// newVaultWithBackup 创建含条目 A 的库，再保存一次使 .bak 为只有 A 的上一版、
// vault.kdbx 为含 A/B 的最新版，返回路径与各版本字节。
func newVaultWithBackup(t *testing.T) (path string, bak, current []byte) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte(restoreTestPassword), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	g, err := db.CreateGroup(GroupInput{Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "A"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateEntry(EntryInput{GroupUUID: g.UUID, Title: "B"}); err != nil {
		t.Fatal(err)
	}
	db.Lock()
	// 第二次保存把含 A 的上一版复制为 .bak，当前文件含 A 与 B。
	bak, err = os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	current, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, bak, current
}

func TestOpenClassifiesCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	db, err := Create(path, []byte(restoreTestPassword), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	db.Lock()
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	headerEnd := kdbx4HeaderEnd(t, valid)

	tamper := func(name string, mutate func([]byte) []byte) {
		t.Run(name, func(t *testing.T) {
			data := mutate(append([]byte(nil), valid...))
			p := filepath.Join(t.TempDir(), "vault.kdbx")
			if err := os.WriteFile(p, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(p, []byte(restoreTestPassword)); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("err = %v, want ErrCorrupt", err)
			}
		})
	}

	// 头部数据区（跳过 12 字节签名与首字段 5 字节头）翻转一个字节。
	tamper("header byte flipped", func(d []byte) []byte {
		d[20] ^= 0xFF
		return d
	})
	// 头部 SHA-256 与内容块 HMAC 之间只改一个哈希字节。
	tamper("header hash flipped", func(d []byte) []byte {
		d[headerEnd] ^= 0xFF
		return d
	})
	// 内容块数据区翻转一个字节：头部 HMAC 仍通过，块 HMAC 失败。
	tamper("content byte flipped", func(d []byte) []byte {
		pos := headerEnd + 64 + 36
		if pos >= len(d) {
			t.Fatalf("vault too small for content byte at %d (len=%d)", pos, len(d))
		}
		d[pos] ^= 0xFF
		return d
	})
	t.Run("truncated at signature", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "vault.kdbx")
		if err := os.WriteFile(p, valid[:12], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p, []byte(restoreTestPassword)); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("err = %v, want ErrCorrupt", err)
		}
	})
	// 文件末尾是 gokeepasslib 写入的 36 字节全零填充（在结束块之后，解码时忽略），
	// 因此只截断尾部填充不算损坏；len-37 才会切到结束块本身。
	for _, cut := range []int{headerEnd - 1, headerEnd + 10, headerEnd + 64, headerEnd + 70, len(valid) - 37} {
		t.Run("truncated_"+strconv.Itoa(cut), func(t *testing.T) {
			if cut <= 12 || cut >= len(valid) {
				t.Fatalf("bad cut %d", cut)
			}
			p := filepath.Join(t.TempDir(), "vault.kdbx")
			if err := os.WriteFile(p, valid[:cut], 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(p, []byte(restoreTestPassword)); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("err = %v, want ErrCorrupt", err)
			}
		})
	}
}

func TestRestoreBackupSucceeds(t *testing.T) {
	path, bak, current := newVaultWithBackup(t)
	corrupted := append([]byte(nil), current...)
	corrupted[len(corrupted)/2] ^= 0xFF
	if err := os.WriteFile(path, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, []byte(restoreTestPassword)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("precondition: err = %v, want ErrCorrupt", err)
	}

	db, err := RestoreBackup(path, []byte(restoreTestPassword))
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	defer db.Lock()

	// 恢复后的内存库是备份版本：只有条目 A。
	list, total := db.ListEntries(Query{})
	if total != 1 || list[0].Title != "A" {
		t.Fatalf("restored entries = %+v total=%d, want only A", list, total)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bak) {
		t.Fatal("vault.kdbx does not equal backup content after restore")
	}
	kept, err := os.ReadFile(path + ".corrupt")
	if err != nil {
		t.Fatalf("corrupt file not preserved: %v", err)
	}
	if !bytes.Equal(kept, corrupted) {
		t.Fatal("vault.kdbx.corrupt does not equal damaged content")
	}
	bakAfter, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bakAfter, bak) {
		t.Fatal("backup file changed during restore")
	}
	if db.Path() != path {
		t.Fatalf("db.Path() = %q", db.Path())
	}
	base, err := computeBaseline(path)
	if err != nil {
		t.Fatal(err)
	}
	if db.Baseline() != base {
		t.Fatal("baseline mismatch after restore")
	}

	// 恢复后的库可继续保存（基线正确，能写入）。
	if _, err := db.CreateEntry(EntryInput{GroupUUID: list[0].GroupUUID, Title: "C"}); err != nil {
		t.Fatalf("save after restore: %v", err)
	}
}

func TestRestoreBackupWrongPasswordKeepsVault(t *testing.T) {
	path, _, current := newVaultWithBackup(t)
	corrupted := append([]byte(nil), current...)
	corrupted[20] ^= 0xFF
	if err := os.WriteFile(path, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(path, []byte("wrong password")); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("err = %v, want ErrWrongPassword", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, corrupted) {
		t.Fatal("vault.kdbx changed on wrong password")
	}
	if _, err := os.Stat(path + ".corrupt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".corrupt should not exist, stat err = %v", err)
	}
}

func TestRestoreBackupMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.kdbx")
	if _, err := RestoreBackup(path, []byte(restoreTestPassword)); !errors.Is(err, ErrBackupNotFound) {
		t.Fatalf("err = %v, want ErrBackupNotFound", err)
	}
}

func TestRestoreBackupUnusable(t *testing.T) {
	path, _, current := newVaultWithBackup(t)
	if err := os.WriteFile(path+".bak", []byte("not a kdbx"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreBackup(path, []byte(restoreTestPassword)); !errors.Is(err, ErrBackupUnusable) {
		t.Fatalf("err = %v, want ErrBackupUnusable", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, current) {
		t.Fatal("vault.kdbx changed with unusable backup")
	}
	if _, err := os.Stat(path + ".corrupt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf(".corrupt should not exist, stat err = %v", err)
	}
}

func TestRestoreBackupWhenVaultFileMissing(t *testing.T) {
	path, bak, _ := newVaultWithBackup(t)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	db, err := RestoreBackup(path, []byte(restoreTestPassword))
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	defer db.Lock()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bak) {
		t.Fatal("vault.kdbx does not equal backup content")
	}
}
