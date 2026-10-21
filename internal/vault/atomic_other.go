//go:build !linux

package vault

func syncDir(string) error { return nil }
