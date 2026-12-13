//go:build linux && (amd64 || arm64)

package x11

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	ipcPrivate = 0        // IPC_PRIVATE
	ipcCreate  = 00001000 // IPC_CREAT
	ipcRmid    = 0        // IPC_RMID
)

// shmTrap holds the System V shared memory system call numbers of one
// architecture, so that no cgo (and no libX11) is needed.
type shmTrap struct{ get, at, ctl, dt uintptr }

var shmTraps = map[string]shmTrap{
	"amd64": {29, 30, 31, 67}, // shmget, shmat, shmctl, shmdt
	"arm64": {194, 196, 195, 197},
}

func newSharedMem(size int) (*SharedMem, error) {
	trap, ok := shmTraps[runtime.GOARCH]
	if !ok {
		return nil, ErrNoSysVShm
	}
	if size <= 0 || size > 1<<30 {
		return nil, fmt.Errorf("共享内存大小无效：%d", size)
	}
	// shmget(key, size, shmflg): IPC_PRIVATE makes the kernel pick a new key.
	id, _, errno := syscall.Syscall(trap.get, ipcPrivate, uintptr(size), ipcCreate|0600)
	if errno != 0 {
		return nil, fmt.Errorf("shmget(%d 字节) 失败：%w", size, errno)
	}
	addr, _, errno := syscall.Syscall(trap.at, id, 0, 0)
	if errno != 0 {
		syscall.Syscall(trap.ctl, id, ipcRmid, 0)
		return nil, fmt.Errorf("shmat 失败：%w", errno)
	}
	// The documented way to turn a kernel address into a pointer without
	// tripping the "possible misuse of unsafe.Pointer" check.
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	return &SharedMem{ID: int(id), Data: unsafe.Slice((*byte)(ptr), size)}, nil
}

func releaseSharedMem(m *SharedMem) error {
	if m == nil || m.ID == 0 {
		return nil
	}
	trap := shmTraps[runtime.GOARCH]
	if _, _, errno := syscall.Syscall(trap.ctl, uintptr(m.ID), ipcRmid, 0); errno != 0 {
		return fmt.Errorf("shmctl(IPC_RMID) 失败：%w", errno)
	}
	return nil
}

func destroySharedMem(m *SharedMem) error {
	if m == nil || len(m.Data) == 0 {
		return nil
	}
	err := releaseSharedMem(m)
	trap := shmTraps[runtime.GOARCH]
	syscall.Syscall(trap.dt, uintptr(unsafe.Pointer(&m.Data[0])), 0, 0)
	m.Data = nil
	m.ID = 0
	return err
}
