//go:build windows

package native

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var getStyle = user32.NewProc("GetWindowLongPtrW")
var setStyle = user32.NewProc("SetWindowLongPtrW")
var setWindowPos = user32.NewProc("SetWindowPos")
var setDwmAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
var getWindowRect = user32.NewProc("GetWindowRect")
var setWindowRgn = user32.NewProc("SetWindowRgn")
var gdi32 = syscall.NewLazyDLL("gdi32.dll")
var createRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
var deleteObject = gdi32.NewProc("DeleteObject")

func Install() func()            { return func() {} }
func BeginPresentation()         {}
func EndPresentation()           {}
func PrepareRest(w *mygo.Window) { w.SetAlwaysOnTop(true) }
func PrepareAlert(w *mygo.Window) bool {
	// MyGo's frameless panels still use an overlapped window with WS_CAPTION.
	// Make the notification a popup so Windows does not add its frame shadow.
	const gwlStyle = ^uintptr(15) // -16
	const wsCaption uintptr = 0x00c00000
	const wsPopup uintptr = 0x80000000
	const swpFrameChanged = 0x0020
	const swpNoMove = 0x0002
	const swpNoSize = 0x0001
	const swpNoZOrder = 0x0004
	const swpNoActivate = 0x0010
	hwnd := w.NativeHandle()
	style, _, _ := getStyle.Call(hwnd, gwlStyle)
	setStyle.Call(hwnd, gwlStyle, (style&^wsCaption)|wsPopup)
	setWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpFrameChanged|swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate)
	// Disable DWM's non-client rendering, which can cast a shadow around
	// frameless tool windows even when MyGo's shadow option is disabled.
	const dwmwaNCRenderingPolicy = 2
	const dwmNCRenderingDisabled uint32 = 1
	policy := dwmNCRenderingDisabled
	setDwmAttribute.Call(hwnd, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&policy)), unsafe.Sizeof(policy))
	// Windows 11 may also draw an outline around a tool window.
	const dwmwaBorderColor = 34
	const dwmColorNone uint32 = 0xfffffffe
	color := dwmColorNone
	setDwmAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&color)), unsafe.Sizeof(color))
	// The window keeps its composited surface when the temporary material is
	// removed. Check the actual style so unsupported systems can fall back.
	const gwlExStyle = ^uintptr(19) // -20
	const wsExNoRedirectionBitmap uintptr = 0x00200000
	exStyle, _, _ := getStyle.Call(hwnd, gwlExStyle)
	w.SetVibrancy(mygo.VibrancyNone)
	if exStyle&wsExNoRedirectionBitmap != 0 {
		// The UI draws the rounded shape; DWM must not apply another corner.
		const dwmwaWindowCornerPreference = 33
		const dwmDoNotRound uint32 = 1
		corner := dwmDoNotRound
		setDwmAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))
		return true
	}
	return false
}
func ShapeAlert(w *mygo.Window) {
	// Native UI windows on Windows do not composite transparent content.
	// Clip the opaque card to the window's rounded outline instead.
	var bounds struct{ left, top, right, bottom int32 }
	hwnd := w.NativeHandle()
	if ok, _, _ := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return
	}
	diameter := uintptr(min(bounds.right-bounds.left, bounds.bottom-bounds.top))
	region, _, _ := createRoundRectRgn.Call(0, 0, uintptr(bounds.right-bounds.left+1), uintptr(bounds.bottom-bounds.top+1), diameter, diameter)
	if region != 0 {
		if ok, _, _ := setWindowRgn.Call(hwnd, region, 1); ok == 0 {
			deleteObject.Call(region)
		}
	}
}
func NonActivating(w *mygo.Window, passive bool) {
	// WS_EX_NOACTIVATE keeps passive reminders from taking the keyboard.
	index := ^uintptr(19)
	style, _, _ := getStyle.Call(w.NativeHandle(), index)
	if passive {
		style |= 0x08000000
	} else {
		style &^= 0x08000000
	}
	_, _, _ = setStyle.Call(w.NativeHandle(), index, style)
}
func InitiallyLocked() bool {
	dll := syscall.NewLazyDLL("wtsapi32.dll")
	query := dll.NewProc("WTSQuerySessionInformationW")
	free := dll.NewProc("WTSFreeMemory")
	var buffer unsafe.Pointer
	var count uint32
	ok, _, _ := query.Call(0, 0xffffffff, 25, uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&count)))
	if ok == 0 || buffer == nil {
		return false
	}
	defer free.Call(uintptr(buffer))
	// WTSINFOEXW: DWORD level, padding, WTSINFOEX_LEVEL1_W (session id,
	// connection state, flags). A flag of zero means locked on Windows 10+.
	return count >= 20 && *(*uint32)(buffer) == 1 && *(*int32)(unsafe.Add(buffer, 16)) == 0
}
