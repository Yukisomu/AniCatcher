//go:build windows

package winutil

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	dwmapi                  = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttr    = dwmapi.NewProc("DwmSetWindowAttribute")
	procLoadImageW          = user32.NewProc("LoadImageW")
	procSendMessageW        = user32.NewProc("SendMessageW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procFindWindowW         = user32.NewProc("FindWindowW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW     = user32.NewProc("CallWindowProcW")
	procSetProcessDpiCtx    = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
)

// EnablePerMonitorDPI marks the process as Per-Monitor V2 DPI aware so WebView2 renders crystal sharp on HiDPI displays.
func EnablePerMonitorDPI() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	const perMonitorAwareV2 = ^uintptr(3)
	if procSetProcessDpiCtx.Find() == nil {
		_, _, _ = procSetProcessDpiCtx.Call(perMonitorAwareV2)
	}
}

// ScaleForDPI converts logical pixels (at 96 DPI) to physical pixels for the current display scaling.
func ScaleForDPI(logical int) int {
	dpi := 96
	if procGetDpiForSystem.Find() == nil {
		if r, _, _ := procGetDpiForSystem.Call(); r >= 96 {
			dpi = int(r)
		}
	}
	return (logical*dpi + 48) / 96
}

const (
	SW_HIDE     = 0
	SW_RESTORE  = 9
	SW_SHOW     = 5
	WM_CLOSE    = 0x0010
	WM_SETICON  = 0x0080
	WM_COMMAND  = 0x0111
	WM_LBUTTONUP = 0x0202
	WM_LBUTTONDBLCLK = 0x0203
	WM_RBUTTONUP = 0x0205
	WM_TRAYICON = 0x8000 + 1

	NIM_ADD    = 0x00000000
	NIM_MODIFY = 0x00000001
	NIM_DELETE = 0x00000002
	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004

	MF_STRING    = 0x00000000
	MF_SEPARATOR = 0x00000800
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	IMAGE_ICON      = 1
	LR_LOADFROMFILE = 0x0010
	LR_DEFAULTSIZE  = 0x0040

	GWLP_WNDPROC = -4
)

// AcquireSingleInstance creates a named mutex. Returns (handle, true) if this is the first instance.
func AcquireSingleInstance(name string) (windows.Handle, bool) {
	ptr, _ := syscall.UTF16PtrFromString(name)
	h, err := windows.CreateMutex(nil, false, ptr)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return 0, false
	}
	if err != nil {
		return 0, true
	}
	return h, true
}

// FocusExistingWindow brings an already-running AniCatcher window (including hidden-to-tray) to the foreground.
func FocusExistingWindow(titles ...string) bool {
	for _, title := range titles {
		if title == "" {
			continue
		}
		tPtr, err := syscall.UTF16PtrFromString(title)
		if err != nil {
			continue
		}
		hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(tPtr)))
		if hwnd != 0 {
			ShowWindowByHandle(hwnd)
			return true
		}
	}
	return false
}

// IsSystemDarkMode returns true when Windows Apps theme is set to dark mode.
func IsSystemDarkMode() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return true
	}
	return v == 0
}

// SetTitleBarTheme toggles Windows 11 immersive dark/light mode title bar on hwnd.
func SetTitleBarTheme(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	var val int32 = 0
	if dark {
		val = 1
	}
	// DWMWA_USE_IMMERSIVE_DARK_MODE = 20
	_, _, _ = procDwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
}

// EnableDarkTitleBar enables Windows 11 immersive dark mode title bar on hwnd.
func EnableDarkTitleBar(hwnd uintptr) {
	SetTitleBarTheme(hwnd, true)
}

// LoadIconFromFile loads a .ico file and returns an HICON handle.
func LoadIconFromFile(path string) uintptr {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0
	}
	h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), IMAGE_ICON, 0, 0, LR_LOADFROMFILE|LR_DEFAULTSIZE)
	return h
}

// SetWindowIcon sets both big and small icons for a window.
func SetWindowIcon(hwnd, hIcon uintptr) {
	if hwnd == 0 || hIcon == 0 {
		return
	}
	procSendMessageW.Call(hwnd, WM_SETICON, 0, hIcon) // ICON_SMALL
	procSendMessageW.Call(hwnd, WM_SETICON, 1, hIcon) // ICON_BIG
}

func ShowWindowByHandle(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, SW_SHOW)
	procShowWindow.Call(hwnd, SW_RESTORE)
	procSetForegroundWindow.Call(hwnd)
}

func HideWindowByHandle(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procShowWindow.Call(hwnd, SW_HIDE)
}

var (
	origWndProc   uintptr
	shouldMinTray func() bool
)

// SubclassCloseToTray intercepts WM_CLOSE so clicking X hides the window instead of quitting when enabled.
func SubclassCloseToTray(hwnd uintptr, checkMinTray func() bool) {
	shouldMinTray = checkMinTray
	cb := syscall.NewCallback(func(h, msg, wParam, lParam uintptr) uintptr {
		if msg == WM_CLOSE && shouldMinTray != nil && shouldMinTray() {
			HideWindowByHandle(h)
			return 0
		}
		ret, _, _ := procCallWindowProcW.Call(origWndProc, h, msg, wParam, lParam)
		return ret
	})
	idx := GWLP_WNDPROC
	origWndProc, _, _ = procSetWindowLongPtrW.Call(hwnd, uintptr(idx), cb)
}

// TrayIcon implements a minimal pure-Win32 system tray icon with a right-click menu.
type TrayIcon struct {
	mu          sync.Mutex
	hwnd        uintptr
	hIcon       uintptr
	lastTip     string
	onShow      func()
	onCheck     func()
	onPauseAll  func()
	onResumeAll func()
	onQuit      func()
}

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

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

type point struct {
	X, Y int32
}

type msgStruct struct {
	HWND    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

func StartTray(iconPath, tooltip string, onShow, onCheck, onPauseAll, onResumeAll, onQuit func()) *TrayIcon {
	t := &TrayIcon{
		onShow:      onShow,
		onCheck:     onCheck,
		onPauseAll:  onPauseAll,
		onResumeAll: onResumeAll,
		onQuit:      onQuit,
	}
	go t.run(iconPath, tooltip)
	return t
}

func (t *TrayIcon) run(iconPath, tooltip string) {
	// Lock this goroutine to its OS thread so Win32 window creation and GetMessageW always share the same message queue.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	className, _ := syscall.UTF16PtrFromString("AniCatcherTrayWnd")
	wndProc := syscall.NewCallback(func(hwnd, msg, wParam, lParam uintptr) uintptr {
		if msg == WM_TRAYICON {
			switch lParam {
			case WM_LBUTTONUP, WM_LBUTTONDBLCLK:
				if t.onShow != nil {
					t.onShow()
				}
			case WM_RBUTTONUP:
				t.showContextMenu(hwnd)
			}
			return 0
		}
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	})

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	t.mu.Lock()
	t.hwnd = hwnd
	t.hIcon = LoadIconFromFile(iconPath)
	t.lastTip = tooltip
	hIcon := t.hIcon
	t.mu.Unlock()

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP
	nid.uCallbackMessage = WM_TRAYICON
	nid.hIcon = hIcon
	tipUTF16, _ := syscall.UTF16FromString(tooltip)
	copy(nid.szTip[:], tipUTF16)
	procShellNotifyIconW.Call(NIM_ADD, uintptr(unsafe.Pointer(&nid)))

	var m msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *TrayIcon) showContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	addItem := func(id uintptr, label string) {
		p, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, MF_STRING, id, uintptr(unsafe.Pointer(p)))
	}
	addItem(1001, "打开主界面")
	addItem(1002, "检查更新")
	procAppendMenuW.Call(menu, MF_SEPARATOR, 0, 0)
	addItem(1004, "全部暂停下载")
	addItem(1005, "全部继续下载")
	procAppendMenuW.Call(menu, MF_SEPARATOR, 0, 0)
	addItem(1003, "退出")

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	switch cmd {
	case 1001:
		if t.onShow != nil {
			t.onShow()
		}
	case 1002:
		if t.onCheck != nil {
			t.onCheck()
		}
	case 1004:
		if t.onPauseAll != nil {
			t.onPauseAll()
		}
	case 1005:
		if t.onResumeAll != nil {
			t.onResumeAll()
		}
	case 1003:
		t.Remove()
		if t.onQuit != nil {
			t.onQuit()
		}
	}
}

// UpdateTooltip dynamically updates the hover tooltip text on the tray icon.
func (t *TrayIcon) UpdateTooltip(tip string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	hwnd := t.hwnd
	if hwnd == 0 || tip == t.lastTip {
		t.mu.Unlock()
		return
	}
	t.lastTip = tip
	t.mu.Unlock()

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = NIF_TIP
	tipUTF16, _ := syscall.UTF16FromString(tip)
	if len(tipUTF16) >= len(nid.szTip) {
		tipUTF16 = append(tipUTF16[:len(nid.szTip)-1], 0)
	}
	copy(nid.szTip[:], tipUTF16)
	procShellNotifyIconW.Call(NIM_MODIFY, uintptr(unsafe.Pointer(&nid)))
}

func (t *TrayIcon) Remove() {
	if t == nil {
		return
	}
	t.mu.Lock()
	hwnd := t.hwnd
	t.hwnd = 0
	t.mu.Unlock()
	if hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	procShellNotifyIconW.Call(NIM_DELETE, uintptr(unsafe.Pointer(&nid)))
}
