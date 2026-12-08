//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

var shellChanged = syscall.NewLazyDLL("shell32.dll").NewProc("SHChangeNotify")

const (
	shcneUpdateItem = 0x00002000
	shcneAssoc      = 0x08000000
	shcnfPath       = 0x0005
)

func refreshIcon() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	path, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return
	}
	shellChanged.Call(shcneUpdateItem, shcnfPath, uintptr(unsafe.Pointer(path)), 0)
	shellChanged.Call(shcneAssoc, 0, 0, 0)
}
