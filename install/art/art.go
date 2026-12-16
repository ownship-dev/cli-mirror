// Package art holds the installer windows' artwork, rendered at 2x by frames/render.mjs, and
// the brand font their text is set in. Windows and the macOS/Linux installer UI share it.
package art

import "embed"

const (
	// W and H are the window's size in points; the frames are twice that.
	W, H = 420, 280
)

//go:embed frames/*.png Geist-Regular.ttf Geist-SemiBold.ttf
var FS embed.FS
