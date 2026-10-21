package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/tobischo/gokeepasslib/v3"
)

var kdbxSignature = []byte{0x03, 0xD9, 0xA2, 0x9A, 0x67, 0xFB, 0x4B, 0xB5}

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
	if err := writeAtomic(db.path, func(w io.Writer) error {
		if err := gokeepasslib.NewEncoder(w).Encode(db.inner); err != nil {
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

// inspectKDBXFile 校验文件头签名与 KDBX 主版本，避免把损坏或旧格式文件
// 误判为主密码错误。KDF / Cipher 的兼容性校验由后续导入任务扩展。
func inspectKDBXFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var head [12]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return ErrInvalidFormat
	}
	if !bytes.Equal(head[:8], kdbxSignature) {
		return ErrInvalidFormat
	}
	if binary.LittleEndian.Uint32(head[8:12])>>16 != 4 {
		return ErrInvalidFormat
	}
	return nil
}
