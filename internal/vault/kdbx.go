package vault

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/tobischo/gokeepasslib/v3"
)

// kdbxHeaderHMACMismatch 是 gokeepasslib 在头部 HMAC 校验失败时返回的错误文本
// （v3.7.0 内部未导出 errInvalidHMACKey）。KDBX4 头部 HMAC 由主密码派生密钥
// 计算，只有这一处失败才归为主密码错误；其余解码失败均为文件损坏。
const kdbxHeaderHMACMismatch = "HMAC-SHA256 of header mismatching"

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
	root.Name = "root"
	db.Content.Root = &gokeepasslib.RootData{Groups: []gokeepasslib.Group{root}}

	v := &DB{inner: db, path: path}
	if err := v.write(); err != nil {
		return nil, err
	}
	return v, nil
}

func Open(path string, password []byte) (*DB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	db, err := decodeKDBX(data, password)
	if err != nil {
		return nil, err
	}
	base, err := computeBaseline(path)
	if err != nil {
		db.Lock()
		return nil, err
	}
	db.path = path
	db.baseline = base
	return db, nil
}

// decodeKDBX 校验结构并用主密码解码 KDBX4 数据，返回尚未绑定路径与基线的 DB。
//
// 错误分类：
//   - 签名/版本不符或 KDF 不支持：InspectKDBX 的既有分类（ErrInvalidFormat / ErrUnsupportedKDF）；
//   - 头部字段、头部 SHA-256、内容块帧畸形：ErrCorrupt（与密码无关）；
//   - 头部 HMAC 不匹配：ErrWrongPassword（密码错误，或头部 HMAC 字节被改动，二者无法再区分）；
//   - 头部 HMAC 通过后的其余解码失败（内容块 HMAC、解压、XML）：ErrCorrupt。
func decodeKDBX(data, password []byte) (*DB, error) {
	if err := InspectKDBX(data); err != nil {
		return nil, err
	}
	if err := validateKDBX4Structure(data); err != nil {
		return nil, err
	}
	db := gokeepasslib.NewDatabase()
	db.Credentials = gokeepasslib.NewPasswordCredentials(string(password))
	if err := gokeepasslib.NewDecoder(bytes.NewReader(data)).Decode(db); err != nil {
		if strings.Contains(err.Error(), kdbxHeaderHMACMismatch) {
			return nil, ErrWrongPassword
		}
		return nil, ErrCorrupt
	}
	if err := db.UnlockProtectedEntries(); err != nil {
		return nil, ErrCorrupt
	}
	return &DB{inner: db}, nil
}

// RestoreBackup 用 vault.kdbx.bak 恢复损坏的密码库，返回已解锁的恢复结果。
// 只有主密码能完整解开备份时才改动磁盘：
//   - 验证失败（备份不存在/不可用/密码错误）时原样返回错误，不触碰任何文件；
//   - 验证通过后把当前损坏文件改名保留为 vault.kdbx.corrupt（覆盖更早的同类文件），
//     再以原子写入把备份内容安装为 vault.kdbx；备份文件本身保持不动。
func RestoreBackup(path string, password []byte) (*DB, error) {
	bak, err := os.ReadFile(path + ".bak")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrBackupNotFound
		}
		return nil, err
	}
	db, err := decodeKDBX(bak, password)
	if err != nil {
		if errors.Is(err, ErrWrongPassword) {
			return nil, ErrWrongPassword
		}
		return nil, fmt.Errorf("%w: %w", ErrBackupUnusable, err)
	}

	corruptPath := path + ".corrupt"
	if err := os.Remove(corruptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		db.Lock()
		return nil, err
	}
	if err := os.Rename(path, corruptPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		db.Lock()
		return nil, err
	}
	if err := writeAtomic(path, func(w io.Writer) error {
		_, err := w.Write(bak)
		return err
	}); err != nil {
		// 写新文件失败：尽力把损坏文件改名回去，保持磁盘状态不变。
		_ = os.Rename(corruptPath, path)
		db.Lock()
		return nil, err
	}
	base := Baseline{Size: int64(len(bak)), SHA256: sha256.Sum256(bak)}
	db.path = path
	db.baseline = base
	return db, nil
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
