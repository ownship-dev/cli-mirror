package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/ownship/cli/install/art"
)

// The layout matches the Windows setup's, in points; scale 2 is a HiDPI display.
const (
	titleTop, titleBottom = 154, 182
	subTop, subBottom     = 186, 236
	hintTop, hintBottom   = 248, 266
	sideMargin            = 24
	busyFrames            = 30
)

var (
	white = color.RGBA{250, 250, 250, 255}
	muted = color.RGBA{161, 161, 170, 255}
	faint = color.RGBA{95, 95, 104, 255}
)

type renderer struct {
	scale            int
	busy             []*image.RGBA
	done, fail       *image.RGBA
	title, sub, hint font.Face
	last             screen
	lastFrame        int
	out              *image.RGBA
}

func newRenderer(scale int) (*renderer, error) {
	r := &renderer{scale: scale, lastFrame: -1}
	names := []string{"done", "error"}
	for i := 0; i < busyFrames; i++ {
		names = append(names, fmt.Sprintf("busy-%02d", i))
	}
	// Decoding 32 PNGs one by one held the window back for a second.
	frames := make([]*image.RGBA, len(names))
	errs := make([]error, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() { frames[i], errs[i] = r.art(name) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	r.done, r.fail, r.busy = frames[0], frames[1], frames[2:]
	var err error
	if r.title, err = face("Geist-SemiBold.ttf", 18*float64(scale)); err != nil {
		return nil, err
	}
	if r.sub, err = face("Geist-Regular.ttf", 13*float64(scale)); err != nil {
		return nil, err
	}
	if r.hint, err = face("Geist-Regular.ttf", 11*float64(scale)); err != nil {
		return nil, err
	}
	return r, nil
}

// art decodes a 2x frame, halved for a 1x display by averaging each 2x2 block.
func (r *renderer) art(name string) (*image.RGBA, error) {
	data, err := art.FS.ReadFile("frames/" + name + ".png")
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	src := image.NewRGBA(image.Rect(0, 0, art.W*2, art.H*2))
	draw.Draw(src, src.Bounds(), img, img.Bounds().Min, draw.Src)
	if r.scale == 2 {
		return src, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, art.W, art.H))
	for y := 0; y < art.H; y++ {
		for x := 0; x < art.W; x++ {
			a, b := src.PixOffset(2*x, 2*y), src.PixOffset(2*x, 2*y+1)
			o := out.PixOffset(x, y)
			for c := 0; c < 4; c++ {
				sum := int(src.Pix[a+c]) + int(src.Pix[a+4+c]) + int(src.Pix[b+c]) + int(src.Pix[b+4+c])
				out.Pix[o+c] = uint8((sum + 2) / 4)
			}
		}
	}
	return out, nil
}

func face(file string, px float64) (font.Face, error) {
	data, err := art.FS.ReadFile(file)
	if err != nil {
		return nil, err
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
}

// frame returns the image for tick t, or nil when it is the one already returned.
func (r *renderer) frame(s screen, t int) *image.RGBA {
	idx := -1
	if s.state == stateBusy {
		idx = t % busyFrames
	}
	if r.out != nil && s == r.last && idx == r.lastFrame {
		return nil
	}
	r.last, r.lastFrame = s, idx
	base := r.done
	switch s.state {
	case stateBusy:
		base = r.busy[idx]
	case stateFail:
		base = r.fail
	}
	if r.out == nil {
		r.out = image.NewRGBA(base.Bounds())
	}
	copy(r.out.Pix, base.Pix)
	r.center(r.title, white, []string{s.title}, titleTop, titleBottom, true)
	r.center(r.sub, muted, r.wrap(r.sub, s.subtitle, 3), subTop, subBottom, false)
	if s.state != stateBusy {
		r.center(r.hint, faint, []string{"Click or press Enter to close"}, hintTop, hintBottom, true)
	}
	return r.out
}

// center draws lines centred horizontally, in the middle of the band or from its top.
func (r *renderer) center(f font.Face, c color.RGBA, lines []string, top, bottom int, middle bool) {
	m := f.Metrics()
	lineH := m.Height.Ceil()
	y := top * r.scale
	if middle {
		y += ((bottom-top)*r.scale - lineH*len(lines)) / 2
	}
	d := font.Drawer{Dst: r.out, Src: image.NewUniform(c), Face: f}
	for _, line := range lines {
		w := d.MeasureString(line).Ceil()
		d.Dot = fixed.P((art.W*r.scale-w)/2, y+m.Ascent.Ceil())
		d.DrawString(line)
		y += lineH
	}
}

// wrap breaks s into at most max lines that fit between the side margins.
func (r *renderer) wrap(f font.Face, s string, max int) []string {
	width := fixed.I((art.W - 2*sideMargin) * r.scale)
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if font.MeasureString(f, next) <= width || line == "" {
			line = next
			continue
		}
		lines = append(lines, line)
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	if len(lines) > max {
		lines = append(lines[:max-1], lines[max-1]+"…")
	}
	return lines
}
