package vault

import (
	"errors"
	"time"
)

type CreateOptions struct {
	KDBXVersion string
	Cipher      string
	Iterations  uint64
	MemoryBytes uint64
	Parallelism uint32
}

func DefaultCreateOptions() CreateOptions {
	return CreateOptions{
		KDBXVersion: "4.0",
		Cipher:      "aes256",
		Iterations:  3,
		MemoryBytes: 64 << 20,
		Parallelism: 2,
	}
}

type Baseline struct {
	Size   int64
	SHA256 [32]byte
}

type Group struct {
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	ParentUUID string `json:"parentUuid,omitempty"`
	Notes      string `json:"notes,omitempty"`
	IconID     int64  `json:"iconId"`
	CreatedAt  string `json:"createdAt"`
	ModifiedAt string `json:"modifiedAt"`
}

type EntrySummary struct {
	UUID         string `json:"uuid"`
	Title        string `json:"title"`
	Username     string `json:"username"`
	URL          string `json:"url"`
	GroupUUID    string `json:"groupUuid"`
	CreatedAt    string `json:"createdAt"`
	ModifiedAt   string `json:"modifiedAt"`
	LastAccessed string `json:"lastAccessedAt,omitempty"`
}

type EntryDetail struct {
	EntrySummary
	Password string `json:"password"`
	Notes    string `json:"notes"`
}

type Query struct {
	Text      string
	GroupUUID string
	Page      int
	PageSize  int
}

type EntryInput struct {
	GroupUUID string `json:"groupUuid"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	URL       string `json:"url"`
	Password  string `json:"password"`
	Notes     string `json:"notes"`
}

type EntryPatch struct {
	GroupUUID *string `json:"groupUuid,omitempty"`
	Title     *string `json:"title,omitempty"`
	Username  *string `json:"username,omitempty"`
	URL       *string `json:"url,omitempty"`
	Password  *string `json:"password,omitempty"`
	Notes     *string `json:"notes,omitempty"`
}

type GroupInput struct {
	ParentUUID string `json:"parentUuid"`
	Name       string `json:"name"`
	Notes      string `json:"notes,omitempty"`
	IconID     int64  `json:"iconId,omitempty"`
}

type GroupPatch struct {
	Name   *string `json:"name,omitempty"`
	Notes  *string `json:"notes,omitempty"`
	IconID *int64  `json:"iconId,omitempty"`
}

var (
	ErrWrongPassword      = errors.New("wrong password")
	ErrCorrupt            = errors.New("corrupt kdbx")
	ErrUnsupportedKDF     = errors.New("unsupported kdf")
	ErrUnsupportedContent = errors.New("unsupported content")
	ErrConflict           = errors.New("vault changed externally")
	ErrVaultExists        = errors.New("vault already exists")
	ErrInvalidFormat      = errors.New("invalid kdbx format")
	ErrTooLarge           = errors.New("file too large")
	ErrInvalidKDFParams   = errors.New("invalid kdf parameters")
	ErrInvalidOption      = errors.New("invalid create option")
	ErrLocked             = errors.New("vault locked")
	ErrNotFound           = errors.New("not found")
	ErrRootGroup          = errors.New("root group is protected")
	ErrBackupNotFound     = errors.New("backup not found")
	ErrBackupUnusable     = errors.New("backup unusable")
)

// normalizeCreateOptions 校验并填默认值；非法参数不会进入 KDF 计算。
func normalizeCreateOptions(opts CreateOptions) (CreateOptions, error) {
	def := DefaultCreateOptions()
	if opts.KDBXVersion == "" {
		opts.KDBXVersion = def.KDBXVersion
	}
	if opts.KDBXVersion != "4.0" && opts.KDBXVersion != "4.1" {
		return opts, ErrInvalidOption
	}
	if opts.Cipher == "" {
		opts.Cipher = def.Cipher
	}
	if opts.Cipher != "aes256" && opts.Cipher != "chacha20" {
		return opts, ErrInvalidOption
	}
	if opts.Iterations == 0 {
		opts.Iterations = def.Iterations
	}
	if opts.MemoryBytes == 0 {
		opts.MemoryBytes = def.MemoryBytes
	}
	if opts.Parallelism == 0 {
		opts.Parallelism = def.Parallelism
	}
	if opts.Iterations < 1 || opts.Iterations > 10 {
		return opts, ErrInvalidKDFParams
	}
	if opts.Parallelism < 1 || opts.Parallelism > 255 {
		return opts, ErrInvalidKDFParams
	}
	if opts.MemoryBytes < 8*1024*uint64(opts.Parallelism) {
		return opts, ErrInvalidKDFParams
	}
	if opts.MemoryBytes > 1<<32-1 {
		return opts, ErrInvalidKDFParams
	}
	return opts, nil
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
