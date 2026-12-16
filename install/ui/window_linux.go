package main

import (
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"

	"github.com/ownship/cli/install/art"
)

// X11 directly, so no toolkit has to be installed; Wayland desktops run it through XWayland.

const radius = 12

// xgb logs to stderr while it falls back from ~/.Xauthority; the terminal stays the script's.
func init() { xgb.Logger = log.New(io.Discard, "", 0) }

func probe() error {
	c, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = pixelFormat(c)
	return err
}

// pixelFormat refuses anything but the 24-bit, 32 bits per pixel TrueColor every desktop uses.
func pixelFormat(c *xgb.Conn) (xproto.ScreenInfo, error) {
	setup := xproto.Setup(c)
	s := setup.DefaultScreen(c)
	if s.RootDepth != 24 && s.RootDepth != 32 {
		return *s, errors.New("unsupported display depth")
	}
	for _, f := range setup.PixmapFormats {
		if f.Depth == s.RootDepth && f.BitsPerPixel == 32 {
			return *s, nil
		}
	}
	return *s, errors.New("unsupported pixel format")
}

type x11 struct {
	c         *xgb.Conn
	screen    xproto.ScreenInfo
	win       xproto.Window
	pix       xproto.Pixmap
	gc        xproto.Gcontext
	w, h      int
	lsb       bool
	maxRows   int
	buf       []byte
	atoms     map[string]xproto.Atom
	closeKeys map[xproto.Keycode]bool
}

func run(a *app, name string) error {
	c, err := xgb.NewConn()
	if err != nil {
		return err
	}
	defer c.Close()
	s, err := pixelFormat(c)
	if err != nil {
		return err
	}
	scale := hidpiScale(c, s.Root)
	x := &x11{c: c, screen: s, w: art.W * scale, h: art.H * scale, atoms: map[string]xproto.Atom{}}
	x.lsb = xproto.Setup(c).ImageByteOrder == xproto.ImageOrderLSBFirst
	// A request carries at most MaximumRequestLength 4-byte units, so images go up in strips.
	x.maxRows = (int(xproto.Setup(c).MaximumRequestLength)*4 - 64) / (x.w * 4)
	r, err := newRenderer(scale)
	if err != nil {
		return err
	}
	if err := x.create(name, scale, r); err != nil {
		return err
	}
	x.closeKeys = keycodes(c, 0xff0d, 0xff8d, 0xff1b) // Return, KP_Enter, Escape

	events := make(chan xgb.Event, 16)
	go func() {
		for {
			ev, err := c.WaitForEvent()
			if ev == nil && err == nil {
				close(events)
				return
			}
			if ev != nil {
				events <- ev
			}
		}
	}()

	tick := time.NewTicker(33 * time.Millisecond)
	defer tick.Stop()
	for t := 0; ; {
		select {
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			x.handle(ev, a)
		case <-tick.C:
			t++
			s, quit := a.current()
			if quit {
				return nil
			}
			if img := r.frame(s, t); img != nil {
				x.blit(img.Pix)
			}
		}
	}
}

func (x *x11) create(name string, scale int, r *renderer) error {
	var err error
	if x.win, err = xproto.NewWindowId(x.c); err != nil {
		return err
	}
	if x.pix, err = xproto.NewPixmapId(x.c); err != nil {
		return err
	}
	if x.gc, err = xproto.NewGcontextId(x.c); err != nil {
		return err
	}
	left, top := x.centre()
	mask := uint32(xproto.EventMaskExposure | xproto.EventMaskButtonPress | xproto.EventMaskKeyPress | xproto.EventMaskStructureNotify)
	if err := xproto.CreateWindowChecked(x.c, x.screen.RootDepth, x.win, x.screen.Root, int16(left), int16(top),
		uint16(x.w), uint16(x.h), 0, xproto.WindowClassInputOutput, x.screen.RootVisual,
		xproto.CwBackPixel|xproto.CwEventMask, []uint32{0x0a0a0a, mask}).Check(); err != nil {
		return err
	}
	xproto.CreatePixmap(x.c, x.screen.RootDepth, x.pix, xproto.Drawable(x.win), uint16(x.w), uint16(x.h))
	// Without this every CopyArea answers with a NoExposure event, thirty a second.
	xproto.CreateGC(x.c, x.gc, xproto.Drawable(x.win), xproto.GcGraphicsExposures, []uint32{0})

	x.text("WM_NAME", "STRING", name)
	x.text("_NET_WM_NAME", "UTF8_STRING", name)
	x.text("WM_CLASS", "STRING", "ownship-installer\x00Ownship\x00")
	// A dialog that cannot be resized: tiling window managers float it instead of tiling it.
	x.atomList("_NET_WM_WINDOW_TYPE", "_NET_WM_WINDOW_TYPE_DIALOG")
	x.atomList("WM_PROTOCOLS", "WM_DELETE_WINDOW")
	// The input hint: i3 and others give keyboard focus only to windows that ask for it.
	x.cardinals("WM_HINTS", x.atom("WM_HINTS"), 1, 1, 0, 0, 0, 0, 0, 0, 0)
	x.cardinals("_MOTIF_WM_HINTS", x.atom("_MOTIF_WM_HINTS"), 2, 0, 0, 0, 0) // decorations off
	const pPosition, pMinSize, pMaxSize = 1 << 2, 1 << 4, 1 << 5
	hints := make([]uint32, 18)
	hints[0] = pPosition | pMinSize | pMaxSize
	hints[1], hints[2] = uint32(left), uint32(top)
	hints[5], hints[6], hints[7], hints[8] = uint32(x.w), uint32(x.h), uint32(x.w), uint32(x.h)
	x.cardinals("WM_NORMAL_HINTS", x.atom("WM_SIZE_HINTS"), hints...)
	x.icon(r)
	x.roundCorners(radius * scale)
	return xproto.MapWindowChecked(x.c, x.win).Check()
}

// centre places the window in the middle of the primary monitor, or of the whole screen.
func (x *x11) centre() (int, int) {
	mx, my, mw, mh := 0, 0, int(x.screen.WidthInPixels), int(x.screen.HeightInPixels)
	if randr.Init(x.c) == nil {
		if rep, err := randr.GetMonitors(x.c, x.screen.Root, true).Reply(); err == nil {
			for i, m := range rep.Monitors {
				if m.Primary || i == 0 {
					mx, my, mw, mh = int(m.X), int(m.Y), int(m.Width), int(m.Height)
				}
				if m.Primary {
					break
				}
			}
		}
	}
	return mx + (mw-x.w)/2, my + (mh-x.h)/2
}

// roundCorners clips the window to a rounded rectangle; no compositor is needed for it.
func (x *x11) roundCorners(r int) {
	if shape.Init(x.c) != nil {
		return
	}
	var rects []xproto.Rectangle
	for y := 0; y < r; y++ {
		dy := float64(r) - float64(y) - 0.5
		inset := r - int(math.Sqrt(float64(r*r)-dy*dy)+0.5)
		rects = append(rects,
			xproto.Rectangle{X: int16(inset), Y: int16(y), Width: uint16(x.w - 2*inset), Height: 1},
			xproto.Rectangle{X: int16(inset), Y: int16(x.h - 1 - y), Width: uint16(x.w - 2*inset), Height: 1})
	}
	rects = append(rects, xproto.Rectangle{X: 0, Y: int16(r), Width: uint16(x.w), Height: uint16(x.h - 2*r)})
	shape.Rectangles(x.c, shape.SoSet, shape.SkBounding, xproto.ClipOrderingUnsorted, x.win, 0, 0, rects)
}

func (x *x11) handle(ev xgb.Event, a *app) {
	switch e := ev.(type) {
	case xproto.ExposeEvent:
		if e.Count == 0 {
			xproto.CopyArea(x.c, xproto.Drawable(x.pix), xproto.Drawable(x.win), x.gc, 0, 0, 0, 0, uint16(x.w), uint16(x.h))
		}
	case xproto.ButtonPressEvent:
		if e.Detail != 1 {
			return
		}
		if a.dismissable() {
			a.dismiss()
			return
		}
		x.move(e)
	case xproto.KeyPressEvent:
		if x.closeKeys[e.Detail] {
			a.dismiss()
		}
	case xproto.ClientMessageEvent:
		if e.Type == x.atom("WM_PROTOCOLS") && xproto.Atom(e.Data.Data32[0]) == x.atom("WM_DELETE_WINDOW") {
			a.dismiss()
		}
	}
}

// move hands a drag to the window manager, the borderless equivalent of a title bar.
func (x *x11) move(e xproto.ButtonPressEvent) {
	xproto.UngrabPointer(x.c, xproto.TimeCurrentTime)
	const moveDirection, sourceApp = 8, 1
	msg := xproto.ClientMessageEvent{
		Format: 32,
		Window: x.win,
		Type:   x.atom("_NET_WM_MOVERESIZE"),
		Data: xproto.ClientMessageDataUnionData32New([]uint32{
			uint32(e.RootX), uint32(e.RootY), moveDirection, uint32(e.Detail), sourceApp,
		}),
	}
	xproto.SendEvent(x.c, false, x.screen.Root,
		xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(msg.Bytes()))
}

// blit converts RGBA to the server's pixel layout, uploads it to the back buffer and shows it.
func (x *x11) blit(rgba []byte) {
	if x.buf == nil {
		x.buf = make([]byte, len(rgba))
	}
	for i := 0; i < len(rgba); i += 4 {
		if x.lsb {
			x.buf[i], x.buf[i+1], x.buf[i+2], x.buf[i+3] = rgba[i+2], rgba[i+1], rgba[i], 0
		} else {
			x.buf[i], x.buf[i+1], x.buf[i+2], x.buf[i+3] = 0, rgba[i], rgba[i+1], rgba[i+2]
		}
	}
	stride := x.w * 4
	for y := 0; y < x.h; y += x.maxRows {
		rows := min(x.maxRows, x.h-y)
		xproto.PutImage(x.c, xproto.ImageFormatZPixmap, xproto.Drawable(x.pix), x.gc,
			uint16(x.w), uint16(rows), 0, int16(y), 0, x.screen.RootDepth, x.buf[y*stride:(y+rows)*stride])
	}
	xproto.CopyArea(x.c, xproto.Drawable(x.pix), xproto.Drawable(x.win), x.gc, 0, 0, 0, 0, uint16(x.w), uint16(x.h))
}

// icon sets _NET_WM_ICON from the done frame's mark, for the taskbar and window switcher.
func (x *x11) icon(r *renderer) {
	const size, cx, cy = 64, 210, 96
	data := []uint32{size, size}
	src, s := r.done, r.scale
	for y := 0; y < size; y++ {
		for i := 0; i < size; i++ {
			p := src.PixOffset((cx-size/2+i)*s, (cy-size/2+y)*s)
			data = append(data, 0xff000000|uint32(src.Pix[p])<<16|uint32(src.Pix[p+1])<<8|uint32(src.Pix[p+2]))
		}
	}
	x.cardinals("_NET_WM_ICON", xproto.AtomCardinal, data...)
}

func (x *x11) atom(name string) xproto.Atom {
	if a, ok := x.atoms[name]; ok {
		return a
	}
	rep, err := xproto.InternAtom(x.c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return xproto.AtomNone
	}
	x.atoms[name] = rep.Atom
	return rep.Atom
}

func (x *x11) text(prop, typ, value string) {
	xproto.ChangeProperty(x.c, xproto.PropModeReplace, x.win, x.atom(prop), x.atom(typ), 8, uint32(len(value)), []byte(value))
}

func (x *x11) atomList(prop string, values ...string) {
	data := make([]byte, 0, 4*len(values))
	for _, v := range values {
		data = binary.LittleEndian.AppendUint32(data, uint32(x.atom(v)))
	}
	xproto.ChangeProperty(x.c, xproto.PropModeReplace, x.win, x.atom(prop), xproto.AtomAtom, 32, uint32(len(values)), data)
}

func (x *x11) cardinals(prop string, typ xproto.Atom, values ...uint32) {
	data := make([]byte, 0, 4*len(values))
	for _, v := range values {
		data = binary.LittleEndian.AppendUint32(data, v)
	}
	xproto.ChangeProperty(x.c, xproto.PropModeReplace, x.win, x.atom(prop), typ, 32, uint32(len(values)), data)
}

// keycodes finds the keys bound to the given keysyms in the current layout.
func keycodes(c *xgb.Conn, syms ...xproto.Keysym) map[xproto.Keycode]bool {
	out := map[xproto.Keycode]bool{}
	setup := xproto.Setup(c)
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	rep, err := xproto.GetKeyboardMapping(c, setup.MinKeycode, count).Reply()
	if err != nil || rep.KeysymsPerKeycode == 0 {
		return out
	}
	per := int(rep.KeysymsPerKeycode)
	for i, ks := range rep.Keysyms {
		for _, want := range syms {
			if ks == want {
				out[setup.MinKeycode+xproto.Keycode(i/per)] = true
			}
		}
	}
	return out
}

// hidpiScale doubles the window where the desktop scales: GDK_SCALE or an Xft.dpi of 144+.
func hidpiScale(c *xgb.Conn, root xproto.Window) int {
	if v, err := strconv.Atoi(os.Getenv("GDK_SCALE")); err == nil && v >= 2 {
		return 2
	}
	rep, err := xproto.GetProperty(c, false, root, xproto.AtomResourceManager, xproto.AtomString, 0, 1<<16).Reply()
	if err != nil {
		return 1
	}
	for _, line := range strings.Split(string(rep.Value), "\n") {
		if v, ok := strings.CutPrefix(line, "Xft.dpi:"); ok {
			if dpi, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && dpi >= 144 {
				return 2
			}
		}
	}
	return 1
}
