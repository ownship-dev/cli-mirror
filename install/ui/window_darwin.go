package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"runtime"
	"structs"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/ownship/cli/install/art"
)

// Cocoa through purego, so the darwin builds cross-compile from Linux without cgo.

// AppKit wants its window and run loop on the process's first thread.
func init() { runtime.LockOSThread() }

const (
	radius                   = 12
	styleBorderless          = 0
	backingBuffered          = 2
	policyRegular            = 0
	alphaNoneSkipLast        = 5
	keyReturn, keyEnter      = 36, 76
	keyEscape                = 53
	frameInterval            = 33 * time.Millisecond
	dockIconHalf             = 32
	markCentreX, markCentreY = 210, 96
)

type nsPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type nsSize struct {
	_    structs.HostLayout
	W, H float64
}

type nsRect struct {
	_      structs.HostLayout
	Origin nsPoint
	Size   nsSize
}

var (
	cgColorSpaceCreateDeviceRGB func() uintptr
	cgBitmapContextCreate       func(data unsafe.Pointer, w, h, bitsPerComponent, bytesPerRow uintptr, space uintptr, info uint32) uintptr
	cgBitmapContextGetData      func(ctx uintptr) unsafe.Pointer
	cgBitmapContextCreateImage  func(ctx uintptr) uintptr
	cgImageRelease              func(img uintptr)
)

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func load() error {
	const flags = purego.RTLD_GLOBAL | purego.RTLD_NOW
	if _, err := purego.Dlopen("/System/Library/Frameworks/Cocoa.framework/Cocoa", flags); err != nil {
		return err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", flags); err != nil {
		return err
	}
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", flags)
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgBitmapContextGetData, cg, "CGBitmapContextGetData")
	purego.RegisterLibFunc(&cgBitmapContextCreateImage, cg, "CGBitmapContextCreateImage")
	purego.RegisterLibFunc(&cgImageRelease, cg, "CGImageRelease")
	return nil
}

func probe() error { return load() }

// cocoa holds what the main-thread callbacks need; there is only ever one window.
type cocoa struct {
	app    *app
	r      *renderer
	nsApp  objc.ID
	win    objc.ID
	layer  objc.ID
	ctx    uintptr
	pixels []byte
	t      int
	shadow bool
}

var ui *cocoa

func run(a *app, name string) error {
	if err := load(); err != nil {
		return err
	}
	pool := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
	defer pool.Send(sel("drain"))

	winClass, err := objc.RegisterClass("OwnshipInstallerWindow", objc.GetClass("NSWindow"), nil, nil, []objc.MethodDef{
		// A borderless window refuses key status unless it says otherwise, and Enter needs it.
		{Cmd: sel("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("canBecomeMainWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("keyDown:"), Fn: func(_ objc.ID, _ objc.SEL, ev objc.ID) {
			switch objc.Send[uint16](ev, sel("keyCode")) {
			case keyReturn, keyEnter, keyEscape:
				ui.app.dismiss()
			}
		}},
	})
	if err != nil {
		return err
	}
	viewClass, err := objc.RegisterClass("OwnshipInstallerView", objc.GetClass("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, ev objc.ID) {
			if ui.app.dismissable() {
				ui.app.dismiss()
				return
			}
			self.Send(sel("window")).Send(sel("performWindowDragWithEvent:"), ev)
		}},
		{Cmd: sel("tick:"), Fn: func(objc.ID, objc.SEL, objc.ID) { ui.tick() }},
	})
	if err != nil {
		return err
	}

	nsApp := class("NSApplication").Send(sel("sharedApplication"))
	nsApp.Send(sel("setActivationPolicy:"), policyRegular)

	frame := nsRect{Size: nsSize{W: art.W, H: art.H}}
	win := objc.ID(winClass).Send(sel("alloc")).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		frame, uint(styleBorderless), uint(backingBuffered), false)
	win.Send(sel("setTitle:"), nsString(name))
	win.Send(sel("setOpaque:"), false)
	win.Send(sel("setBackgroundColor:"), class("NSColor").Send(sel("clearColor")))
	win.Send(sel("setHasShadow:"), true)
	win.Send(sel("setReleasedWhenClosed:"), false)

	view := objc.ID(viewClass).Send(sel("alloc")).Send(sel("initWithFrame:"), frame)
	view.Send(sel("setWantsLayer:"), true)
	layer := view.Send(sel("layer"))
	layer.Send(sel("setCornerRadius:"), float64(radius))
	layer.Send(sel("setMasksToBounds:"), true)
	win.Send(sel("setContentView:"), view)
	win.Send(sel("center"))

	scale := 1
	if objc.Send[float64](win, sel("backingScaleFactor")) >= 2 {
		scale = 2
	}
	layer.Send(sel("setContentsScale:"), float64(scale))
	r, err := newRenderer(scale)
	if err != nil {
		return err
	}
	w, h := art.W*scale, art.H*scale
	ctx := cgBitmapContextCreate(nil, uintptr(w), uintptr(h), 8, uintptr(w*4), cgColorSpaceCreateDeviceRGB(), alphaNoneSkipLast)
	if ctx == 0 {
		return os.ErrInvalid
	}
	ui = &cocoa{app: a, r: r, nsApp: nsApp, win: win, layer: layer, ctx: ctx,
		pixels: unsafe.Slice((*byte)(cgBitmapContextGetData(ctx)), w*h*4)}
	ui.dockIcon()
	ui.tick()

	win.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	nsApp.Send(sel("activateIgnoringOtherApps:"), true)

	go func() {
		// Its own pool per tick: this thread is not AppKit's and has none.
		runtime.LockOSThread()
		for range time.Tick(frameInterval) {
			p := class("NSAutoreleasePool").Send(sel("alloc")).Send(sel("init"))
			view.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("tick:"), objc.ID(0), false)
			p.Send(sel("drain"))
		}
	}()
	nsApp.Send(sel("run"))
	return nil
}

// tick runs on the main thread: it closes the window when asked, else shows the next frame.
func (c *cocoa) tick() {
	s, quit := c.app.current()
	if quit {
		c.win.Send(sel("orderOut:"), objc.ID(0))
		os.Exit(0)
	}
	c.t++
	img := c.r.frame(s, c.t)
	if img == nil {
		return
	}
	copy(c.pixels, img.Pix)
	cg := cgBitmapContextCreateImage(c.ctx)
	tx := class("CATransaction")
	tx.Send(sel("begin"))
	// Layers cross-fade a new image by default, which smears the animation.
	tx.Send(sel("setDisableActions:"), true)
	c.layer.Send(sel("setContents:"), objc.ID(cg))
	tx.Send(sel("commit"))
	cgImageRelease(cg)
	if !c.shadow {
		c.win.Send(sel("invalidateShadow"))
		c.shadow = true
	}
}

// dockIcon shows the mark in the Dock instead of the generic executable icon.
func (c *cocoa) dockIcon() {
	src := c.r.done
	s := c.r.scale
	half := dockIconHalf * s
	crop := src.SubImage(image.Rect((markCentreX*s)-half, (markCentreY*s)-half, (markCentreX*s)+half, (markCentreY*s)+half))
	var buf bytes.Buffer
	if png.Encode(&buf, crop) != nil {
		return
	}
	b := buf.Bytes()
	data := class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&b[0]), uint(len(b)))
	icon := class("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), data)
	if icon != 0 {
		c.nsApp.Send(sel("setApplicationIconImage:"), icon)
	}
}

func nsString(s string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), s)
}
