package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"sort"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/ownship/cli/install/art"
)

const (
	winW, winH     = art.W, art.H
	artW, artH     = winW * 2, winH * 2
	animTimer      = 1
	closeTimer     = 2
	frameInterval  = 33
	autoCloseAfter = 8000
)

type state int

const (
	stateBusy state = iota
	stateDone
	stateError
)

type screen struct{ title, subtitle string }

var (
	user32                     = windows.NewLazySystemDLL("user32.dll")
	gdi32                      = windows.NewLazySystemDLL("gdi32.dll")
	dwmapi                     = windows.NewLazySystemDLL("dwmapi.dll")
	procRegisterClassEx        = user32.NewProc("RegisterClassExW")
	procCreateWindowEx         = user32.NewProc("CreateWindowExW")
	procDefWindowProc          = user32.NewProc("DefWindowProcW")
	procGetMessage             = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessage        = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessage            = user32.NewProc("PostMessageW")
	procSendMessage            = user32.NewProc("SendMessageW")
	procSendMessageTimeout     = user32.NewProc("SendMessageTimeoutW")
	procShowWindow             = user32.NewProc("ShowWindow")
	procSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procInvalidateRect         = user32.NewProc("InvalidateRect")
	procBeginPaint             = user32.NewProc("BeginPaint")
	procEndPaint               = user32.NewProc("EndPaint")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procLoadCursor             = user32.NewProc("LoadCursorW")
	procLoadIcon               = user32.NewProc("LoadIconW")
	procReleaseCapture         = user32.NewProc("ReleaseCapture")
	procDrawText               = user32.NewProc("DrawTextW")
	procSetWindowPos           = user32.NewProc("SetWindowPos")
	procSystemParametersInfo   = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem        = user32.NewProc("GetDpiForSystem")
	procSetDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procStretchBlt             = gdi32.NewProc("StretchBlt")
	procSetStretchBltMode      = gdi32.NewProc("SetStretchBltMode")
	procSetBrushOrgEx          = gdi32.NewProc("SetBrushOrgEx")
	procSetBkMode              = gdi32.NewProc("SetBkMode")
	procSetTextColor           = gdi32.NewProc("SetTextColor")
	procCreateFont             = gdi32.NewProc("CreateFontW")
	procDwmSetWindowAttribute  = dwmapi.NewProc("DwmSetWindowAttribute")
	procRtlMoveMemory          = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
)

type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

type paintStruct struct {
	hdc         uintptr
	erase       int32
	rcPaint     rect
	restore     int32
	incUpdate   int32
	rgbReserved [32]byte
}

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type bitmapInfo struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
	colors        [1]uint32
}

type window struct {
	hwnd  uintptr
	dpi   uint32
	busy  []string
	frame int

	// The 2x artwork of the current frame, as a DIB the paint code stretches to the window.
	artDC   uintptr
	artBits unsafe.Pointer

	titleFont, subFont, hintFont uintptr

	mu      sync.Mutex
	state   state
	screen  screen
	pending *struct {
		state  state
		screen screen
	}
}

// Only one window per process, which the window procedure reaches through this.
var win *window

func newWindow(busy screen) *window {
	if procSetDpiAwarenessContext.Find() == nil {
		procSetDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	}
	w := &window{dpi: 96, screen: busy}
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d != 0 {
			w.dpi = uint32(d)
		}
	}
	entries, _ := art.FS.ReadDir("frames")
	for _, e := range entries {
		if len(e.Name()) > 5 && e.Name()[:5] == "busy-" {
			w.busy = append(w.busy, "frames/"+e.Name())
		}
	}
	sort.Strings(w.busy)
	win = w

	w.createArt()
	w.makeFonts()
	w.loadArt(w.busy[0])

	instance, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	className, _ := windows.UTF16PtrFromString("OwnshipSetup")
	iconName, _ := windows.UTF16PtrFromString("APP")
	icon, _, _ := procLoadIcon.Call(instance, uintptr(unsafe.Pointer(iconName)))
	cursor, _, _ := procLoadCursor.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{
		style:     0x00020000 | 0x0001 | 0x0002, // CS_DROPSHADOW | CS_VREDRAW | CS_HREDRAW
		wndProc:   windows.NewCallback(wndProc),
		instance:  instance,
		icon:      icon,
		iconSm:    icon,
		cursor:    cursor,
		className: className,
	}
	wc.size = uint32(unsafe.Sizeof(wc))
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	width, height := w.scaled(winW), w.scaled(winH)
	var work rect
	procSystemParametersInfo.Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0) // SPI_GETWORKAREA
	x := work.left + (work.right-work.left-int32(width))/2
	y := work.top + (work.bottom-work.top-int32(height))/2
	title, _ := windows.UTF16PtrFromString(fmt.Sprintf("Ownship CLI %s", version))
	w.hwnd, _, _ = procCreateWindowEx.Call(
		0x00040000, // WS_EX_APPWINDOW: a taskbar button for a borderless window
		uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		0x80000000|0x00020000, // WS_POPUP | WS_MINIMIZEBOX
		uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, instance, 0)

	// Rounded corners on Windows 11; earlier versions keep square ones.
	round := uint32(2)
	procDwmSetWindowAttribute.Call(w.hwnd, 33, uintptr(unsafe.Pointer(&round)), 4)
	procShowWindow.Call(w.hwnd, 5) // SW_SHOW
	procSetForegroundWindow.Call(w.hwnd)
	procSetTimer.Call(w.hwnd, animTimer, frameInterval, 0)
	return w
}

func (w *window) scaled(v int) int { return v * int(w.dpi) / 96 }

// finish is called from the worker goroutine; the window thread applies it.
func (w *window) finish(s state, sc screen) {
	w.mu.Lock()
	w.pending = &struct {
		state  state
		screen screen
	}{s, sc}
	w.mu.Unlock()
	procPostMessage.Call(w.hwnd, 0x8000, 0, 0) // WM_APP
}

func (w *window) loop() {
	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (w *window) close() { procDestroyWindow.Call(w.hwnd) }

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	w := win
	switch message {
	case 0x0014: // WM_ERASEBKGND: the paint covers everything
		return 1
	case 0x000F: // WM_PAINT
		w.paint(hwnd)
		return 0
	case 0x0113: // WM_TIMER
		if wParam == closeTimer {
			w.close()
			return 0
		}
		w.frame = (w.frame + 1) % len(w.busy)
		w.loadArt(w.busy[w.frame])
		procInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case 0x8000: // WM_APP: the work finished
		w.mu.Lock()
		p := w.pending
		w.mu.Unlock()
		if p != nil {
			w.state, w.screen = p.state, p.screen
			procKillTimer.Call(hwnd, animTimer)
			if p.state == stateDone {
				w.loadArt("frames/done.png")
				procSetTimer.Call(hwnd, closeTimer, autoCloseAfter, 0)
			} else {
				w.loadArt("frames/error.png")
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case 0x0201: // WM_LBUTTONDOWN: drag while working, close once finished
		if w.state != stateBusy {
			w.close()
			return 0
		}
		procReleaseCapture.Call()
		procSendMessage.Call(hwnd, 0x00A1, 2, 0) // WM_NCLBUTTONDOWN, HTCAPTION
		return 0
	case 0x0100: // WM_KEYDOWN
		if w.state != stateBusy && (wParam == 0x0D || wParam == 0x1B) { // Enter, Esc
			w.close()
		}
		return 0
	case 0x0010: // WM_CLOSE: never half way through an install
		if w.state == stateBusy {
			return 0
		}
	case 0x02E0: // WM_DPICHANGED
		w.dpi = uint32(wParam & 0xffff)
		w.makeFonts()
		// lParam points at the suggested rect; copied out rather than converted to a pointer.
		var r rect
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&r)), lParam, unsafe.Sizeof(r))
		procSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x0004|0x0010)
		return 0
	case 0x0002: // WM_DESTROY
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(hwnd, message, wParam, lParam)
	return ret
}

func (w *window) createArt() {
	bi := bitmapInfo{width: artW, height: -artH, planes: 1, bitCount: 32}
	bi.size = uint32(unsafe.Sizeof(bi) - unsafe.Sizeof(bi.colors))
	w.artDC, _, _ = procCreateCompatibleDC.Call(0)
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(w.artDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	procSelectObject.Call(w.artDC, bmp)
	w.artBits = bits
}

// loadArt decodes one PNG into the DIB as BGRA; decoding per frame keeps memory to one frame.
func (w *window) loadArt(name string) {
	data, err := art.FS.ReadFile(name)
	if err != nil {
		return
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	dst := unsafe.Slice((*byte)(w.artBits), artW*artH*4)
	b := img.Bounds()
	if b.Dx() != artW || b.Dy() != artH {
		return
	}
	if rgba, ok := img.(*image.RGBA); ok {
		for i := 0; i < artW*artH*4; i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = rgba.Pix[i+2], rgba.Pix[i+1], rgba.Pix[i], 255
		}
		return
	}
	for y := 0; y < artH; y++ {
		for x := 0; x < artW; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			i := (y*artW + x) * 4
			dst[i], dst[i+1], dst[i+2], dst[i+3] = byte(bl>>8), byte(g>>8), byte(r>>8), 255
		}
	}
}

func (w *window) makeFonts() {
	for _, f := range []uintptr{w.titleFont, w.subFont, w.hintFont} {
		if f != 0 {
			procDeleteObject.Call(f)
		}
	}
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	font := func(px, weight int) uintptr {
		f, _, _ := procCreateFont.Call(uintptr(-int32(w.scaled(px))), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
		return f
	}
	w.titleFont, w.subFont, w.hintFont = font(18, 600), font(13, 400), font(11, 400)
}

func (w *window) paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	width, height := w.scaled(winW), w.scaled(winH)
	mem, _, _ := procCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procCreateCompatibleBitmap.Call(hdc, uintptr(width), uintptr(height))
	old, _, _ := procSelectObject.Call(mem, bmp)

	procSetStretchBltMode.Call(mem, 4) // HALFTONE
	procSetBrushOrgEx.Call(mem, 0, 0, 0)
	procStretchBlt.Call(mem, 0, 0, uintptr(width), uintptr(height), w.artDC, 0, 0, artW, artH, 0x00CC0020)

	procSetBkMode.Call(mem, 1) // TRANSPARENT
	w.text(mem, w.titleFont, rgb(250, 250, 250), w.screen.title, 154, 182, 0x0001|0x0020|0x0004|0x0800)
	w.text(mem, w.subFont, rgb(161, 161, 170), w.screen.subtitle, 186, 236, 0x0001|0x0010|0x0800|0x8000)
	if w.state != stateBusy {
		w.text(mem, w.hintFont, rgb(95, 95, 104), "Click or press Enter to close", 248, 266, 0x0001|0x0020|0x0004|0x0800)
	}

	procBitBlt.Call(hdc, 0, 0, uintptr(width), uintptr(height), mem, 0, 0, 0x00CC0020)
	procSelectObject.Call(mem, old)
	procDeleteObject.Call(bmp)
	procDeleteDC.Call(mem)
	procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// text draws within a horizontal band given in unscaled pixels.
func (w *window) text(dc, font uintptr, color uint32, s string, top, bottom int, format uintptr) {
	if s == "" {
		return
	}
	procSelectObject.Call(dc, font)
	procSetTextColor.Call(dc, uintptr(color))
	r := rect{int32(w.scaled(24)), int32(w.scaled(top)), int32(w.scaled(winW - 24)), int32(w.scaled(bottom))}
	str, _ := windows.UTF16PtrFromString(s)
	procDrawText.Call(dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), format)
}

func rgb(r, g, b byte) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }
