//go:build windows

package main

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	registerClass    = user32.NewProc("RegisterClassExW")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	getMessage       = user32.NewProc("GetMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	postMessage      = user32.NewProc("PostMessageW")
	createPopupMenu  = user32.NewProc("CreatePopupMenu")
	appendMenu       = user32.NewProc("AppendMenuW")
	trackPopupMenu   = user32.NewProc("TrackPopupMenu")
	destroyMenu      = user32.NewProc("DestroyMenu")
	setForeground    = user32.NewProc("SetForegroundWindow")
	getCursorPos     = user32.NewProc("GetCursorPos")
)

const (
	wmNull        = 0x0000
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmLButtonDbl  = 0x0203
	wmRButtonUp   = 0x0205
	wmTray        = 0x8001
	wmTrayShow    = 0x8002
	wmTrayHide    = 0x8003
	wmTrayTip     = 0x8004
	menuOpen      = 1
	menuQuit      = 2
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type trayIcon struct {
	mu     sync.Mutex
	hwnd   uintptr
	icon   uintptr
	shown  bool
	tip    string
	onOpen func()
	onQuit func()
	ready  chan struct{}
}

var tray = &trayIcon{tip: "Silk", ready: make(chan struct{})}

func startTray(onOpen, onQuit func()) {
	tray.onOpen, tray.onQuit = onOpen, onQuit
	go tray.loop()
}

func showTray(on bool) {
	if on {
		tray.post(wmTrayShow)
		return
	}
	tray.post(wmTrayHide)
}

func setTrayTip(tip string) {
	tray.mu.Lock()
	tray.tip = tip
	tray.mu.Unlock()
	tray.post(wmTrayTip)
}

func stopTray() {
	tray.post(wmTrayHide)
	time.Sleep(100 * time.Millisecond)
}

func (t *trayIcon) post(message uintptr) {
	select {
	case <-t.ready:
		postMessage.Call(t.hwnd, message, 0, 0)
	default:
	}
}

func (t *trayIcon) loop() {
	runtime.LockOSThread()
	if registerClass.Find() != nil || shellNotify.Find() != nil {
		return
	}

	inst, _, _ := moduleHandle.Call(0)
	name, _ := syscall.UTF16PtrFromString("SilkTray")
	class := wndClassEx{WndProc: syscall.NewCallback(t.proc), Instance: inst, ClassName: name}
	class.Size = uint32(unsafe.Sizeof(class))
	if atom, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return
	}

	title, _ := syscall.UTF16PtrFromString("Silk")
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	t.hwnd = hwnd
	t.icon, _, _ = loadImage.Call(inst, 1, 1, 0, 0, 0x40)
	close(t.ready)

	var m winMsg
	for {
		got, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(got) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *trayIcon) data() notifyIconData {
	t.mu.Lock()
	tip := t.tip
	t.mu.Unlock()
	d := notifyIconData{Wnd: t.hwnd, ID: 1, Flags: 0x1 | 0x2 | 0x4, CallbackMessage: wmTray, Icon: t.icon}
	d.Size = uint32(unsafe.Sizeof(d))
	fill(d.Tip[:], tip)
	return d
}

func (t *trayIcon) proc(hwnd, message, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTrayShow:
		if !t.shown {
			d := t.data()
			d.Flags |= 0x10
			d.InfoFlags = 0x4 | 0x20
			d.BalloonIcon = t.icon
			fill(d.InfoTitle[:], "Silk is still reuploading")
			fill(d.Info[:], "It finishes in the background, then closes by itself. Click the tray icon to open it again.")
			shellNotify.Call(0, uintptr(unsafe.Pointer(&d)))
			t.shown = true
		}
		return 0
	case wmTrayHide:
		if t.shown {
			d := t.data()
			shellNotify.Call(2, uintptr(unsafe.Pointer(&d)))
			t.shown = false
		}
		return 0
	case wmTrayTip:
		if t.shown {
			d := t.data()
			d.Flags = 0x4
			shellNotify.Call(1, uintptr(unsafe.Pointer(&d)))
		}
		return 0
	case wmTray:
		switch lParam & 0xFFFF {
		case wmLButtonUp, wmLButtonDbl:
			go t.onOpen()
		case wmRButtonUp, wmContextMenu:
			t.menu(hwnd)
		}
		return 0
	}
	ret, _, _ := defWindowProc.Call(hwnd, message, wParam, lParam)
	return ret
}

func (t *trayIcon) menu(hwnd uintptr) {
	var pt point
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer destroyMenu.Call(menu)

	open, _ := syscall.UTF16PtrFromString("Open Silk")
	quit, _ := syscall.UTF16PtrFromString("Stop and quit")
	appendMenu.Call(menu, 0, menuOpen, uintptr(unsafe.Pointer(open)))
	appendMenu.Call(menu, 0x800, 0, 0)
	appendMenu.Call(menu, 0, menuQuit, uintptr(unsafe.Pointer(quit)))

	setForeground.Call(hwnd)
	choice, _, _ := trackPopupMenu.Call(menu, 0x100|0x2|0x20, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	postMessage.Call(hwnd, wmNull, 0, 0)
	switch choice {
	case menuOpen:
		go t.onOpen()
	case menuQuit:
		go t.onQuit()
	}
}
