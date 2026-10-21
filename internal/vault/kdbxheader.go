package vault

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// MaxImportBytes 是导入 vault 的大小上限。
const MaxImportBytes = 64 << 20

// argon2idUUID 是 KDBX 4 中 Argon2id KDF 的 UUID
// （9E298B19-56DB-4773-B23D-FC3EC6F0A1E6）。注意 Argon2d 的 UUID 是
// EF636DDF-8C29-444B-91F7-A9A403E30A0C，即 gokeepasslib 的 KdfArgon2。
var argon2idUUID = []byte{0x9E, 0x29, 0x8B, 0x19, 0x56, 0xDB, 0x47, 0x73, 0xB2, 0x3D, 0xFC, 0x3E, 0xC6, 0xF0, 0xA1, 0xE6}

func kdbxSignature() []byte {
	return []byte{0x03, 0xD9, 0xA2, 0x9A, 0x67, 0xFB, 0x4B, 0xB5}
}

// InspectKDBX 校验 KDBX 签名、主版本与 KDF 兼容性。
func InspectKDBX(data []byte) error {
	if len(data) < 12 {
		return ErrInvalidFormat
	}
	if !bytes.Equal(data[:8], kdbxSignature()) {
		return ErrInvalidFormat
	}
	version := binary.LittleEndian.Uint32(data[8:12])
	if version>>16 != 4 {
		return ErrInvalidFormat
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	// gokeepasslib 只实现 Argon2d，非 Argon2d UUID 会被误当 AES-KDF，
	// 必须在解码前拒绝 Argon2id。
	if bytes.Contains(head, argon2idUUID) {
		return ErrUnsupportedKDF
	}
	return nil
}

func inspectKDBXFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return err
	}
	return InspectKDBX(head[:n])
}

// Import 从 r 读取 KDBX 内容写入 path；replace 为 false 时拒绝覆盖。
func Import(path string, r io.Reader, replace bool) error {
	data, err := io.ReadAll(io.LimitReader(r, MaxImportBytes+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > MaxImportBytes {
		return ErrTooLarge
	}
	if err := InspectKDBX(data); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		if !replace {
			return ErrVaultExists
		}
		if err := backupFile(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeAtomic(path, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// Export 将磁盘上的原始 vault 文件写入 w，不做重新编码。
func Export(path string, w io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}
