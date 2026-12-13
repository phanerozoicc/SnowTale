package x11

import "errors"

// ErrNoSysVShm is returned where SysV shared memory is not available.
var ErrNoSysVShm = errors.New("这个平台不支持 SysV 共享内存")

// SharedMem is a SysV shared memory segment mapped into this process.
// The X server maps the same segment, which makes image uploads cheap.
type SharedMem struct {
	ID   int // SysV segment id (0 when unsupported)
	Data []byte
}

// NewSharedMem creates a segment of the given size and maps it read/write.
func NewSharedMem(size int) (*SharedMem, error) { return newSharedMem(size) }

// Release marks the segment for removal without unmapping it. The kernel
// keeps the memory alive until the last process detaches it (this process
// and the X server), so nothing leaks even if this process is killed.
func (m *SharedMem) Release() error { return releaseSharedMem(m) }

// Destroy marks the segment for removal and unmaps it from this process.
func (m *SharedMem) Destroy() error { return destroySharedMem(m) }
