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

var (
	ErrWrongPassword      = errors.New("wrong password")
	ErrCorrupt            = errors.New("corrupt kdbx")
	ErrUnsupportedKDF     = errors.New("unsupported kdf")
	ErrUnsupportedContent = errors.New("unsupported content")
	ErrConflict           = errors.New("vault changed externally")
	ErrVaultExists        = errors.New("vault already exists")
	ErrInvalidFormat      = errors.New("invalid kdbx format")
	ErrTooLarge           = errors.New("file too large")
)

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }
