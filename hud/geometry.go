package hud

import "image"

// Where the HUD is in a 1920x1080 frame of a 1v1 game, as in
// tools/hud/geometry.py: change both together.
var (
	// The right player's panel is this far right of the left player's.
	p2Offset = 737
	// Each box covers a little more than the digits or icons, so that a
	// shaken percent still fits.
	percentBox = image.Rect(500, 902, 722, 1002)
	stocksBox  = image.Rect(472, 1030, 600, 1070)
)

// box scales a 1080p box for player 0 (left) or 1 (right) to a frame of the
// given size, rounding as the Python crop does.
func box(r image.Rectangle, player int, bounds image.Rectangle) image.Rectangle {
	r = r.Add(image.Pt(p2Offset*player, 0))
	sx := float64(bounds.Dx()) / 1920
	sy := float64(bounds.Dy()) / 1080
	return image.Rect(
		bounds.Min.X+roundHalfEven(float64(float64(r.Min.X)*sx)), bounds.Min.Y+roundHalfEven(float64(float64(r.Min.Y)*sy)),
		bounds.Min.X+roundHalfEven(float64(float64(r.Max.X)*sx)), bounds.Min.Y+roundHalfEven(float64(float64(r.Max.Y)*sy)),
	)
}

// roundHalfEven rounds like Python's round().
func roundHalfEven(f float64) int {
	n := int(f)
	d := f - float64(n)
	switch {
	case d > 0.5, d == 0.5 && n%2 == 1:
		return n + 1
	}
	return n
}
