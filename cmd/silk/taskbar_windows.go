//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32          = syscall.NewLazyDLL("ole32.dll")
	coInitialize   = ole32.NewProc("CoInitializeEx")
	coCreate       = ole32.NewProc("CoCreateInstance")
	findWindow     = syscall.NewLazyDLL("user32.dll").NewProc("FindWindowW")
	clsidTaskbar   = syscall.GUID{Data1: 0x56FDF344, Data2: 0xFD6D, Data3: 0x11d0, Data4: [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	iidTaskbarList = syscall.GUID{Data1: 0xEA1AFB91, Data2: 0x9E28, Data3: 0x4B86, Data4: [8]byte{0x90, 0xE9, 0x9E, 0x9F, 0x8A, 0x5E, 0xEF, 0xAF}}
	barUpdates     = make(chan barState, 16)
)

func init() {
	go runTaskbar()
}

func setTaskbar(s barState) {
	select {
	case barUpdates <- s:
	default:
	}
}

type comObject struct {
	vtable *[11]uintptr
}

func silkWindow() uintptr {
	class, _ := syscall.UTF16PtrFromString("Chrome_WidgetWin_1")
	title, _ := syscall.UTF16PtrFromString("Silk")
	hwnd, _, _ := findWindow.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	return hwnd
}

func runTaskbar() {
	runtime.LockOSThread()
	if err := coInitialize.Find(); err != nil {
		return
	}
	coInitialize.Call(0, 2)

	var obj *comObject
	hr, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsidTaskbar)), 0, 1, uintptr(unsafe.Pointer(&iidTaskbarList)), uintptr(unsafe.Pointer(&obj)))
	if hr != 0 || obj == nil {
		for range barUpdates {
		}
		return
	}
	list := uintptr(unsafe.Pointer(obj))
	vtable := obj.vtable
	syscall.SyscallN(vtable[3], list)

	for s := range barUpdates {
		hwnd := silkWindow()
		if hwnd == 0 {
			continue
		}
		flags := map[barMode]uintptr{barNone: 0, barNormal: 2, barPaused: 8}[s.Mode]
		syscall.SyscallN(vtable[10], list, hwnd, flags)
		if s.Mode != barNone && s.Total > 0 {
			syscall.SyscallN(vtable[9], list, hwnd, uintptr(s.Done), uintptr(s.Total))
		}
	}
}
