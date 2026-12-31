//go:build windows

package main

import (
	"context"
	"log/slog"
	"runtime"
	"syscall"
	"unsafe"
)

type trayCallbacks struct {
	UIURL     string
	CloudURL  string
	LogPath   string
	Connected func() bool
	OnProbe   func()
	OnQuit    func()
}

const (
	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmUser          = 0x0400
	wmTrayCallback  = wmUser + 101
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfGrayed    = 0x00000001
	mfDisabled  = 0x00000002

	tpmRightButton = 0x0002
	tpmNonotify    = 0x0080
	tpmReturnCmd   = 0x0100

	swHide       = 0
	swShowNormal = 1

	idiApplication = 32512

	menuOpenUI    = 1001
	menuOpenCloud = 1002
	menuProbe     = 1003
	menuOpenLog   = 1004
	menuQuit      = 1009
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	procGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")

	procRegisterClassExW        = user32.NewProc("RegisterClassExW")
	procCreateWindowExW         = user32.NewProc("CreateWindowExW")
	procDefWindowProcW          = user32.NewProc("DefWindowProcW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procPostQuitMessage         = user32.NewProc("PostQuitMessage")
	procPostMessageW            = user32.NewProc("PostMessageW")
	procGetMessageW             = user32.NewProc("GetMessageW")
	procTranslateMessage        = user32.NewProc("TranslateMessage")
	procDispatchMessageW        = user32.NewProc("DispatchMessageW")
	procRegisterWindowMessageW  = user32.NewProc("RegisterWindowMessageW")
	procLoadIconW               = user32.NewProc("LoadIconW")
	procCreateIconIndirect      = user32.NewProc("CreateIconIndirect")
	procDestroyIcon             = user32.NewProc("DestroyIcon")
	procCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	procDestroyMenu             = user32.NewProc("DestroyMenu")
	procAppendMenuW             = user32.NewProc("AppendMenuW")
	procTrackPopupMenu          = user32.NewProc("TrackPopupMenu")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procShowWindow              = user32.NewProc("ShowWindow")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")

	procCreateBitmap = gdi32.NewProc("CreateBitmap")
	procDeleteObject = gdi32.NewProc("DeleteObject")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hwnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

var (
	activeTrayCB      trayCallbacks
	taskbarCreatedMsg uint32
	activeNID         notifyIconDataW
)

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}

func openBrowser(u string) {
	if u == "" {
		return
	}
	_, _, _ = procShellExecuteW.Call(0, uintptr(unsafe.Pointer(utf16Ptr("open"))), uintptr(unsafe.Pointer(utf16Ptr(u))), 0, 0, swShowNormal)
}

func hideStandaloneConsole() {
	var pids [2]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), 2)
	if n == 1 {
		hwnd, _, _ := procGetConsoleWindow.Call()
		if hwnd != 0 {
			_, _, _ = procShowWindow.Call(hwnd, swHide)
		}
	}
}

func createBrandTrayIcon() uintptr {
	const size = 32
	var pixels [size * size]uint32
	// BGRA: dark teal #0c3b4c background, bright aurora teal #2dd4bf "U" glyph
	bg := uint32(0xFF4C3B0C)
	fg := uint32(0xFFBFD42D)
	trans := uint32(0x00000000)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Rounded corners (radius ~6)
			dx, dy := 0, 0
			if x < 6 {
				dx = 6 - x
			} else if x >= size-6 {
				dx = x - (size - 7)
			}
			if y < 6 {
				dy = 6 - y
			} else if y >= size-6 {
				dy = y - (size - 7)
			}
			if dx*dx+dy*dy > 36 {
				pixels[y*size+x] = trans
				continue
			}
			pixels[y*size+x] = bg
		}
	}
	// Draw crisp U mark centered inside 32x32
	for y := 7; y <= 23; y++ {
		for x := 8; x <= 11; x++ {
			pixels[y*size+x] = fg
		}
		for x := 20; x <= 23; x++ {
			pixels[y*size+x] = fg
		}
	}
	for y := 21; y <= 24; y++ {
		for x := 9; x <= 22; x++ {
			pixels[y*size+x] = fg
		}
	}

	var mask [size * (size / 8)]byte
	hbmColor, _, _ := procCreateBitmap.Call(size, size, 1, 32, uintptr(unsafe.Pointer(&pixels[0])))
	if hbmColor == 0 {
		h, _, _ := procLoadIconW.Call(0, idiApplication)
		return h
	}
	hbmMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	defer procDeleteObject.Call(hbmColor)
	if hbmMask != 0 {
		defer procDeleteObject.Call(hbmMask)
	}
	ii := iconInfo{
		fIcon:    1,
		hbmMask:  hbmMask,
		hbmColor: hbmColor,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hIcon == 0 {
		h, _, _ := procLoadIconW.Call(0, idiApplication)
		return h
	}
	return hIcon
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	status := "○ 云端重连中…"
	if activeTrayCB.Connected != nil && activeTrayCB.Connected() {
		status = "● 已加密连接云端"
	}
	_, _, _ = procAppendMenuW.Call(menu, mfString|mfGrayed|mfDisabled, 0, uintptr(unsafe.Pointer(utf16Ptr(status))))
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(menu, mfString, menuOpenUI, uintptr(unsafe.Pointer(utf16Ptr("打开本机 Agent 管理页"))))
	if activeTrayCB.CloudURL != "" {
		_, _, _ = procAppendMenuW.Call(menu, mfString, menuOpenCloud, uintptr(unsafe.Pointer(utf16Ptr("打开云端 UniWorker 平台"))))
	}
	_, _, _ = procAppendMenuW.Call(menu, mfString, menuProbe, uintptr(unsafe.Pointer(utf16Ptr("立即探活已接入 MCP"))))
	if activeTrayCB.LogPath != "" {
		_, _, _ = procAppendMenuW.Call(menu, mfString, menuOpenLog, uintptr(unsafe.Pointer(utf16Ptr("查看本机运行日志 (agent.log)"))))
	}
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(menu, mfString, menuQuit, uintptr(unsafe.Pointer(utf16Ptr("退出 UniWorker Agent"))))

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmNonotify|tpmRightButton, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	_, _, _ = procPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case menuOpenUI:
		openBrowser(activeTrayCB.UIURL)
	case menuOpenCloud:
		openBrowser(activeTrayCB.CloudURL)
	case menuProbe:
		if activeTrayCB.OnProbe != nil {
			go activeTrayCB.OnProbe()
		}
	case menuOpenLog:
		openBrowser(activeTrayCB.LogPath)
	case menuQuit:
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&activeNID)))
		_, _, _ = procDestroyWindow.Call(hwnd)
		if activeTrayCB.OnQuit != nil {
			activeTrayCB.OnQuit()
		}
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if taskbarCreatedMsg != 0 && msg == taskbarCreatedMsg {
		_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&activeNID)))
		return 0
	}
	switch msg {
	case wmTrayCallback:
		switch uint32(lParam & 0xFFFF) {
		case wmLButtonUp, wmLButtonDblClk:
			openBrowser(activeTrayCB.UIURL)
		case wmRButtonUp, wmContextMenu:
			showTrayMenu(hwnd)
		}
		return 0
	case wmClose:
		_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&activeNID)))
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func startSystemTray(ctx context.Context, cb trayCallbacks) {
	hideStandaloneConsole()
	activeTrayCB = cb

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hInst, _, _ := procGetModuleHandleW.Call(0)
		clsName := utf16Ptr("UniWorkerAgentTray")
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(trayWndProc),
			hInstance:     hInst,
			lpszClassName: clsName,
		}
		atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			slog.Warn("tray RegisterClassExW failed", "err", err)
			return
		}
		hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(utf16Ptr("UniWorker Agent"))), 0, 0, 0, 0, 0, 0, 0, hInst, 0)
		if hwnd == 0 {
			slog.Warn("tray CreateWindowExW failed", "err", err)
			return
		}

		tbm, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(utf16Ptr("TaskbarCreated"))))
		taskbarCreatedMsg = uint32(tbm)

		hIcon := createBrandTrayIcon()
		defer func() {
			if hIcon != 0 {
				_, _, _ = procDestroyIcon.Call(hIcon)
			}
		}()

		nid := notifyIconDataW{
			cbSize:           uint32(unsafe.Sizeof(notifyIconDataW{})),
			hwnd:             hwnd,
			uID:              1,
			uFlags:           nifMessage | nifIcon | nifTip,
			uCallbackMessage: wmTrayCallback,
			hIcon:            hIcon,
		}
		tip, _ := syscall.UTF16FromString("UniWorker 本机 Agent（左键打开管理页 · 右键菜单）")
		copy(nid.szTip[:len(nid.szTip)-1], tip)
		activeNID = nid

		ok, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&activeNID)))
		if ok == 0 {
			slog.Warn("tray Shell_NotifyIconW failed (may be running in non-interactive session)")
			return
		}
		slog.Info("windows system tray icon registered")

		go func() {
			<-ctx.Done()
			_, _, _ = procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}()

		var m winMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
}
