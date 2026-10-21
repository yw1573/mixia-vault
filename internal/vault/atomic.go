package vault

import (
	"crypto/sha256"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

func computeBaseline(path string) (Baseline, error) {
	f, err := os.Open(path)
	if err != nil {
		return Baseline{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return Baseline{}, err
	}
	var b Baseline
	b.Size = n
	copy(b.SHA256[:], h.Sum(nil))
	return b, nil
}

func writeAtomic(path string, write func(io.Writer) error) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := write(tmp); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	// rename 成功即视为提交；目录 fsync 失败只记录，不改变提交结果。
	if err := syncDir(dir); err != nil {
		slog.Warn("sync dir failed", "dir", dir, "error", err)
	}
	return nil
}

func backupFile(path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	return writeAtomic(path+".bak", func(w io.Writer) error {
		_, err := io.Copy(w, src)
		return err
	})
}
