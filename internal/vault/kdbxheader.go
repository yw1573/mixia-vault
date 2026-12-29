package vault

import (
	"bytes"
	"crypto/sha256"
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

// validateKDBX4Structure 在不使用主密码的前提下校验 KDBX4 外层结构：
// 头部字段帧、头部 SHA-256 与内容块帧边界。调用前 data 必须已通过 InspectKDBX。
//
// 头部 SHA-256 与密码无关：不匹配说明头部损坏，直接判为 ErrCorrupt，
// 不会因为密码是否正确而产生歧义。内容块帧边界校验用于在进入 gokeepasslib
// 解码前拦截截断/畸形文件——该库按帧长度直接切片，畸形输入可能触发 panic。
func validateKDBX4Structure(data []byte) error {
	// 签名与版本已由 InspectKDBX 校验，这里从 12 字节后开始遍历头部字段。
	offset := 12
	for {
		if len(data)-offset < 5 {
			return ErrCorrupt
		}
		id := data[offset]
		length := int64(binary.LittleEndian.Uint32(data[offset+1 : offset+5]))
		offset += 5
		if length > int64(len(data)-offset) {
			return ErrCorrupt
		}
		offset += int(length)
		if id == 0 {
			break
		}
	}
	headerEnd := offset
	if len(data)-headerEnd < 64 {
		return ErrCorrupt
	}
	want := sha256.Sum256(data[:headerEnd])
	if !bytes.Equal(want[:], data[headerEnd:headerEnd+32]) {
		return ErrCorrupt
	}
	// KDBX4 内容块：每块 = 32 字节 HMAC + 4 字节长度 + 数据；长度为 0 的块结束。
	pos := headerEnd + 64
	for {
		if len(data)-pos < 36 {
			return ErrCorrupt
		}
		length := int64(binary.LittleEndian.Uint32(data[pos+32 : pos+36]))
		pos += 36
		if length > int64(len(data)-pos) {
			return ErrCorrupt
		}
		pos += int(length)
		if length == 0 {
			return nil
		}
	}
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
