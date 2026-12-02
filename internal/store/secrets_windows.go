//go:build windows

package store

import (
	"syscall"
	"unsafe"
)

var (
	crypt32           = syscall.NewLazyDLL("crypt32.dll")
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procProtectData   = crypt32.NewProc("CryptProtectData")
	procUnprotectData = crypt32.NewProc("CryptUnprotectData")
	procLocalFree     = kernel32.NewProc("LocalFree")
)

type blob struct {
	Size uint32
	Data *byte
}

func newBlob(b []byte) *blob {
	if len(b) == 0 {
		return &blob{}
	}
	return &blob{Size: uint32(len(b)), Data: &b[0]}
}

func (b *blob) bytes() []byte {
	out := make([]byte, b.Size)
	copy(out, unsafe.Slice(b.Data, b.Size))
	return out
}

const cryptProtectUIForbidden = 0x1

func protect(b []byte) ([]byte, error) {
	var out blob
	r, _, err := procProtectData.Call(uintptr(unsafe.Pointer(newBlob(b))), 0, 0, 0, 0, cryptProtectUIForbidden, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.Data)))
	return out.bytes(), nil
}

func unprotect(b []byte) ([]byte, error) {
	var out blob
	r, _, err := procUnprotectData.Call(uintptr(unsafe.Pointer(newBlob(b))), 0, 0, 0, 0, cryptProtectUIForbidden, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.Data)))
	return out.bytes(), nil
}
