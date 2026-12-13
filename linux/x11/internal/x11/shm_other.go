//go:build !linux || (!amd64 && !arm64)

package x11

func newSharedMem(size int) (*SharedMem, error) { return nil, ErrNoSysVShm }

func releaseSharedMem(m *SharedMem) error { return nil }

func destroySharedMem(m *SharedMem) error { return nil }
