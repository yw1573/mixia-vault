package vault

import (
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"

	"github.com/tobischo/gokeepasslib/v3"
)

type DB struct {
	inner    *gokeepasslib.Database
	path     string
	baseline Baseline
}

func Create(path string, password []byte, opts CreateOptions) (*DB, error) {
	opts, err := normalizeCreateOptions(opts)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); err == nil {
		return nil, ErrVaultExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	var db *gokeepasslib.Database
	if opts.KDBXVersion == "4.1" {
		db = gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion41())
	} else {
		db = gokeepasslib.NewDatabase(gokeepasslib.WithDatabaseKDBXVersion40())
	}
	db.Credentials = gokeepasslib.NewPasswordCredentials(string(password))
	fh := db.Header.FileHeaders
	fh.KdfParameters.UUID = gokeepasslib.KdfArgon2
	fh.KdfParameters.Iterations = opts.Iterations
	fh.KdfParameters.Memory = opts.MemoryBytes
	fh.KdfParameters.Parallelism = opts.Parallelism
	fh.CompressionFlags = gokeepasslib.GzipCompressionFlag
	ivLen := 16
	if opts.Cipher == "chacha20" {
		fh.CipherID = gokeepasslib.CipherChaCha20
		ivLen = 12
	} else {
		fh.CipherID = gokeepasslib.CipherAES
	}
	iv := make([]byte, ivLen)
	if _, err := rand.Read(iv); err != nil {
		return nil, err
	}
	fh.EncryptionIV = iv

	root := gokeepasslib.NewGroup()
	root.Name = "Root"
	db.Content.Root = &gokeepasslib.RootData{Groups: []gokeepasslib.Group{root}}

	v := &DB{inner: db, path: path}
	if err := v.write(); err != nil {
		return nil, err
	}
	return v, nil
}

func Open(path string, password []byte) (*DB, error) {
	if err := inspectKDBXFile(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials(string(password))
	if err := gokeepasslib.NewDecoder(f).Decode(db); err != nil {
		return nil, ErrWrongPassword
	}
	if err := db.UnlockProtectedEntries(); err != nil {
		return nil, ErrCorrupt
	}
	base, err := computeBaseline(path)
	if err != nil {
		return nil, err
	}
	return &DB{inner: db, path: path, baseline: base}, nil
}

func (db *DB) Save() error {
	if db.inner == nil {
		return ErrLocked
	}
	if err := db.checkBaseline(); err != nil {
		return err
	}
	// 兼容性检查前移到备份之前，避免被拒绝的保存替换旧 .bak；
	// write() 内保留同一检查作为纵深防御。
	if err := checkCompatible(db.inner); err != nil {
		return err
	}
	if err := backupFile(db.path); err != nil {
		return err
	}
	return db.write()
}

func (db *DB) checkBaseline() error {
	cur, err := computeBaseline(db.path)
	if err != nil {
		return ErrConflict
	}
	if cur != db.baseline {
		return ErrConflict
	}
	return nil
}

func (db *DB) write() error {
	if db.inner == nil {
		return ErrLocked
	}
	if err := checkCompatible(db.inner); err != nil {
		return err
	}
	if err := writeAtomic(db.path, func(w io.Writer) error {
		// 内存约定为明文；Encoder.Encode 假定 protected 值已加密（其内部先
		// Unlock 再 Lock），直接编码会把明文当密文解开。先 Lock 对齐约定，
		// 无论成败都要恢复明文态，避免后续读写错乱。
		// 正确性前提：Open 后必先 UnlockProtectedEntries（置 groupChildOrder
		// 为 Default），使本次前置 Lock 与 Encode 内部 Unlock 的密钥流遍历
		// 顺序对齐；未来若新增"解码后未经 Unlock 直接 write"的路径，密钥流
		// 顺序会错位并损坏文件。
		if err := db.inner.LockProtectedEntries(); err != nil {
			return err
		}
		if err := gokeepasslib.NewEncoder(w).Encode(db.inner); err != nil {
			// 恢复失败则内存停留密文态，下次前置 Lock 会二次加密损坏文件，必须留痕。
			if rerr := db.inner.UnlockProtectedEntries(); rerr != nil {
				slog.Error("unlock restore failed", "error", rerr)
			}
			return err
		}
		return db.inner.UnlockProtectedEntries()
	}); err != nil {
		return err
	}
	base, err := computeBaseline(db.path)
	if err != nil {
		return err
	}
	db.baseline = base
	return nil
}

func (db *DB) Lock() {
	if db.inner == nil {
		return
	}
	_ = db.inner.LockProtectedEntries()
	db.inner = nil
}

func (db *DB) Baseline() Baseline { return db.baseline }

func (db *DB) Path() string { return db.path }
