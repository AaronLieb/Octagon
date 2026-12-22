package hud

import (
	"image"
	"image/color"
)

// input turns a box of an image into a network's input: RGB in 0..1,
// channels first, w x h, scaled down by averaging each output pixel's area of
// the box, as OpenCV's INTER_AREA does. Boxes are never smaller than inputs.
func input(img image.Image, r image.Rectangle, w, h int) []float32 {
	sw, sh := r.Dx(), r.Dy()
	src := make([]float32, 3*sw*sh)
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			c := color.RGBAModel.Convert(img.At(r.Min.X+x, r.Min.Y+y)).(color.RGBA)
			i := y*sw + x
			src[i], src[sw*sh+i], src[2*sw*sh+i] = float32(c.R), float32(c.G), float32(c.B)
		}
	}
	xs := areaWeights(sw, w)
	ys := areaWeights(sh, h)
	out := make([]float32, 3*w*h)
	for c := 0; c < 3; c++ {
		plane := src[c*sw*sh:]
		for oy, wy := range ys {
			for ox, wx := range xs {
				var sum float64
				for _, a := range wy {
					row := plane[a.i*sw:]
					for _, b := range wx {
						sum += a.w * b.w * float64(row[b.i])
					}
				}
				out[c*w*h+oy*w+ox] = float32(sum / 255)
			}
		}
	}
	return out
}

type weight struct {
	i int
	w float64
}

// areaWeights gives, for each of n output pixels, the source pixels it covers
// out of m and how much of each, summing to 1.
func areaWeights(m, n int) [][]weight {
	scale := float64(m) / float64(n)
	out := make([][]weight, n)
	for o := range out {
		lo, hi := float64(o)*scale, float64(o+1)*scale
		for i := int(lo); i < m && float64(i) < hi; i++ {
			cover := min(hi, float64(i+1)) - max(lo, float64(i))
			if cover > 1e-9 {
				out[o] = append(out[o], weight{i, cover / scale})
			}
		}
	}
	return out
}
