//go:build windows

package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	createWindow     = user32.NewProc("CreateWindowExW")
	destroyWindow    = user32.NewProc("DestroyWindow")
	loadImage        = user32.NewProc("LoadImageW")
	foregroundWindow = user32.NewProc("GetForegroundWindow")
	moduleHandle     = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")
	shellNotify      = syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")
)

type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            syscall.GUID
	BalloonIcon     uintptr
}

func silkFocused() bool {
	hwnd := silkWindow()
	if hwnd == 0 {
		return false
	}
	fg, _, _ := foregroundWindow.Call()
	return fg == hwnd
}

func fill(dst []uint16, s string) {
	src, _ := syscall.UTF16FromString(s)
	if len(src) > len(dst) {
		src = src[:len(dst)-1]
		src = append(src, 0)
	}
	copy(dst, src)
}

func notify(title, body string) {
	notifying.Add(1)
	go func() {
		defer notifying.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if shellNotify.Find() != nil {
			return
		}

		inst, _, _ := moduleHandle.Call(0)
		class, _ := syscall.UTF16PtrFromString("STATIC")
		name, _ := syscall.UTF16PtrFromString("Silk")
		hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, ^uintptr(2), 0, inst, 0)
		if hwnd == 0 {
			return
		}
		defer destroyWindow.Call(hwnd)

		icon, _, _ := loadImage.Call(inst, 1, 1, 0, 0, 0x40)
		data := notifyIconData{Wnd: hwnd, ID: 1, Flags: 0x2 | 0x4 | 0x10, Icon: icon, InfoFlags: 0x4 | 0x20, BalloonIcon: icon}
		data.Size = uint32(unsafe.Sizeof(data))
		fill(data.Tip[:], "Silk")
		fill(data.InfoTitle[:], title)
		fill(data.Info[:], body)

		if ok, _, _ := shellNotify.Call(0, uintptr(unsafe.Pointer(&data))); ok == 0 {
			return
		}
		time.Sleep(8 * time.Second)
		shellNotify.Call(2, uintptr(unsafe.Pointer(&data)))
	}()
}
