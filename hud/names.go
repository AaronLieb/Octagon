package hud

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// The VS screen before a game names each fighter at the top, in white
// letters on a black banner. As in tools/hud/names.py: change both together.
var (
	// nameBox is where the left player's name is in a 1920x1080 frame; the
	// right one's is nameOffset further right.
	nameBox    = image.Rect(120, 20, 900, 140)
	nameOffset = 970
)

const (
	white      = 190   // min(R, G, B) of the letters
	rowFill    = 0.04  // a row of letters is at least this much white
	minLine    = 0.022 // a line is at least this much of the frame's height
	oneLine    = 0.055 // a name on one line is at least this high, one on two less
	dark       = 80    // max(R, G, B) of the banner behind the letters
	minDark    = 0.6   // at least this much of what isn't letters is banner
	maxLetters = 0.6   // letters are at most this much of a line
	lineHeight = 32    // lines are scaled to this high for the reader
	maxWidth   = 480
)

// lineNet reads a line of letters: 3x3 convolutions with ReLU and max
// pooling, then a letter, or none, for each column (CTC). It is
// tools/hud/names_model.py's network, with batch norm folded in.
type lineNet struct {
	Alphabet string   `json:"alphabet"`
	Convs    []layer  `json:"convs"`
	Pools    [][2]int `json:"pools"` // each convolution's pooling, high by wide
	Head     layer    `json:"head"`
}

func loadLineNet(data []byte) (*lineNet, error) {
	var n lineNet
	if err := json.Unmarshal(data, &n); err != nil {
		return nil, fmt.Errorf("read names model: %w", err)
	}
	if len(n.Pools) != len(n.Convs) {
		return nil, fmt.Errorf("names model: %d convolutions but %d poolings", len(n.Convs), len(n.Pools))
	}
	for _, l := range append(ptrs(n.Convs), &n.Head) {
		var err error
		if l.W, err = floats(l.W64); err != nil {
			return nil, err
		}
		if l.B, err = floats(l.B64); err != nil {
			return nil, err
		}
		l.W64, l.B64 = "", ""
	}
	h := lineHeight
	for _, p := range n.Pools {
		h /= p[0]
	}
	if n.Head.In != n.Convs[len(n.Convs)-1].Out*h || n.Head.Out != len(n.Alphabet)+1 {
		return nil, fmt.Errorf("names model: head is %d to %d, want %d to %d", n.Head.In, n.Head.Out, n.Convs[len(n.Convs)-1].Out*h, len(n.Alphabet)+1)
	}
	return &n, nil
}

// read reads a line, lineHeight high and channels first, and returns its
// letters and how sure the network is: of the least sure letter, 0 for none.
func (n *lineNet) read(x []float32, w int) (string, float64) {
	c, h := 1, lineHeight
	for i, l := range n.Convs {
		x = convReLU(x, c, h, w, l)
		c = l.Out
		x, h, w = pool(x, c, h, w, n.Pools[i][0], n.Pools[i][1])
	}
	var out strings.Builder
	sure, last, letters := 1.0, 0, false
	col := make([]float32, c*h)
	for xx := 0; xx < w; xx++ {
		for ci := 0; ci < c; ci++ {
			for y := 0; y < h; y++ {
				col[ci*h+y] = x[(ci*h+y)*w+xx]
			}
		}
		k, s := argmax(linear(col, n.Head))
		if k != 0 {
			sure, letters = math.Min(sure, s), true
		}
		if k != last && k != 0 {
			out.WriteByte(n.Alphabet[k-1])
		}
		last = k
	}
	if !letters {
		return "", 0
	}
	return out.String(), sure
}

// pool is max pooling by ph x pw with the same stride, dropping what's left over.
func pool(x []float32, c, h, w, ph, pw int) ([]float32, int, int) {
	oh, ow := h/ph, w/pw
	out := make([]float32, c*oh*ow)
	for ci := 0; ci < c; ci++ {
		src, dst := x[ci*h*w:], out[ci*oh*ow:]
		for y := 0; y < oh; y++ {
			for xx := 0; xx < ow; xx++ {
				m := float32(math.Inf(-1))
				for dy := 0; dy < ph; dy++ {
					for dx := 0; dx < pw; dx++ {
						m = max(m, src[(y*ph+dy)*w+xx*pw+dx])
					}
				}
				dst[y*ow+xx] = m
			}
		}
	}
	return out, oh, ow
}

// span is rows or columns [lo, hi).
type span struct{ lo, hi int }

// spans are the runs of true in flags, joining runs at most gap apart.
func spans(flags []bool, gap int) []span {
	var out []span
	for i, f := range flags {
		if !f {
			continue
		}
		if n := len(out); n > 0 && i-out[n-1].hi <= gap {
			out[n-1].hi = i + 1
		} else {
			out = append(out, span{i, i + 1})
		}
	}
	return out
}

// gray is a box of an image: each pixel's min(R, G, B), and max(R, G, B).
type gray struct {
	w, h     int
	min, max []float32
}

func grayOf(img image.Image, r image.Rectangle) gray {
	g := gray{w: r.Dx(), h: r.Dy(), min: make([]float32, r.Dx()*r.Dy()), max: make([]float32, r.Dx()*r.Dy())}
	if rgba, ok := img.(*image.RGBA); ok { // as screenshots and video frames are: faster
		for y := 0; y < g.h; y++ {
			for x := 0; x < g.w; x++ {
				p := rgba.Pix[rgba.PixOffset(r.Min.X+x, r.Min.Y+y):]
				g.min[y*g.w+x] = float32(min(p[0], p[1], p[2]))
				g.max[y*g.w+x] = float32(max(p[0], p[1], p[2]))
			}
		}
		return g
	}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			c := color.RGBAModel.Convert(img.At(r.Min.X+x, r.Min.Y+y)).(color.RGBA)
			g.min[y*g.w+x] = float32(min(c.R, c.G, c.B))
			g.max[y*g.w+x] = float32(max(c.R, c.G, c.B))
		}
	}
	return g
}

// nameLines finds the lines of a side's name, as its whiteness in boxes of
// g, or none if it doesn't look like the VS screen. frameHeight is the
// image's.
func nameLines(g gray, frameHeight int) []image.Rectangle {
	letter := func(x, y int) bool { return g.min[y*g.w+x] >= white }
	rowFlags := make([]bool, g.h)
	for y := range rowFlags {
		n := 0
		for x := 0; x < g.w; x++ {
			if letter(x, y) {
				n++
			}
		}
		rowFlags[y] = float64(n) >= rowFill*float64(g.w)
	}
	var rows []span
	for _, r := range spans(rowFlags, 2) {
		if float64(r.hi-r.lo) >= minLine*float64(frameHeight) {
			rows = append(rows, r)
		}
	}
	switch {
	case len(rows) == 1 && float64(rows[0].hi-rows[0].lo) >= oneLine*float64(frameHeight):
	case len(rows) == 2 && float64(rows[0].hi-rows[0].lo) < oneLine*float64(frameHeight) && float64(rows[1].hi-rows[1].lo) < oneLine*float64(frameHeight):
	default:
		// Long names take two lines of smaller letters: one small line alone is half a name.
		return nil
	}
	var out []image.Rectangle
	for _, r := range rows {
		lh := r.hi - r.lo
		colFlags := make([]bool, g.w)
		for x := range colFlags {
			for y := r.lo; y < r.hi; y++ {
				if letter(x, y) {
					colFlags[x] = true
					break
				}
			}
		}
		best, mass := span{}, -1
		for _, c := range spans(colFlags, lh) {
			n := 0
			for y := r.lo; y < r.hi; y++ {
				for x := c.lo; x < c.hi; x++ {
					if letter(x, y) {
						n++
					}
				}
			}
			if n > mass {
				best, mass = c, n
			}
		}
		// float64() rounds each product, as Python does: without it the
		// compiler may fuse it with roundHalfEven's subtraction (FMA).
		py, px := roundHalfEven(float64(float64(lh)*0.1)), roundHalfEven(float64(float64(lh)*0.15))
		box := image.Rect(max(0, best.lo-px), max(0, r.lo-py), min(g.w, best.hi+px), min(g.h, r.hi+py))
		letters, banner, other := 0, 0, 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				switch {
				case letter(x, y):
					letters++
				case g.max[y*g.w+x] < dark:
					banner++
					other++
				default:
					other++
				}
			}
		}
		if float64(letters) > maxLetters*float64(box.Dx()*box.Dy()) || float64(banner) < minDark*float64(other) {
			return nil
		}
		out = append(out, box)
	}
	return out
}

// lineInput scales a line of g to the reader's input: lineHeight high, 0..1.
func lineInput(g gray, r image.Rectangle) ([]float32, int) {
	w := max(lineHeight/2, min(maxWidth, roundHalfEven(float64(float64(r.Dx())*lineHeight/float64(r.Dy())))))
	xs, ys := areaWeights(r.Dx(), w), areaWeights(r.Dy(), lineHeight)
	out := make([]float32, w*lineHeight)
	for oy, wy := range ys {
		for ox, wx := range xs {
			var sum float64
			for _, a := range wy {
				for _, b := range wx {
					sum += a.w * b.w * float64(g.min[(r.Min.Y+a.i)*g.w+r.Min.X+b.i])
				}
			}
			out[oy*w+ox] = float32(sum / 255)
		}
	}
	return out, w
}

// name reads one side's name off the VS screen: its lines joined by spaces,
// and how sure the reader is, or "" if there is none.
func (r *Reader) name(img image.Image, side int) (string, float64) {
	b := nameBox.Add(image.Pt(nameOffset*side, 0))
	g := grayOf(img, box(b, 0, img.Bounds()))
	var words []string
	sure := 1.0
	for _, l := range nameLines(g, img.Bounds().Dy()) {
		x, w := lineInput(g, l)
		text, s := r.names.read(x, w)
		words = append(words, text)
		sure = math.Min(sure, s)
	}
	if len(words) == 0 {
		return "", 0
	}
	return strings.Join(words, " "), sure
}
