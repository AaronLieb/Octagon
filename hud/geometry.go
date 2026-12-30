package hud

import "image"

// Where the HUD is in a 1920x1080 frame of a 1v1 game, as in
// tools/hud/geometry.py: change both together.
var (
	p2Offset = 737
	// Boxes are a little bigger than the digits so that a shaken percent fits.
	percentBox = image.Rect(500, 902, 722, 1002)
	stocksBox  = image.Rect(472, 1030, 600, 1070)
)

// box rounds as the Python crop does.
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
