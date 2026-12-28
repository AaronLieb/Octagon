// Package hud reads Super Smash Bros. Ultimate's HUD from a frame of a 1v1
// game: each player's percent and stocks, and before a game the fighters'
// names on the VS screen. The readers are small neural networks trained in
// tools/hud and run here in plain Go.
package hud

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

// net is a reader: 3x3 convolutions, each followed by ReLU and 2x2 max
// pooling, then a hidden layer with ReLU and one output layer per question.
// It is the network in tools/hud/model.py, with batch norm folded in.
type net struct {
	Kind          string
	Width, Height int
	Convs         []layer
	Hidden        layer
	Heads         []layer
}

type layer struct {
	In  int       `json:"in"`
	Out int       `json:"out"`
	W   []float32 `json:"-"`
	B   []float32 `json:"-"`
	W64 string    `json:"w"`
	B64 string    `json:"b"`
}

func loadNet(data []byte) (*net, error) {
	var raw struct {
		Kind   string  `json:"kind"`
		Width  int     `json:"width"`
		Height int     `json:"height"`
		Convs  []layer `json:"convs"`
		Hidden layer   `json:"hidden"`
		Heads  []layer `json:"heads"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("read model: %w", err)
	}
	n := &net{Kind: raw.Kind, Width: raw.Width, Height: raw.Height, Convs: raw.Convs, Hidden: raw.Hidden, Heads: raw.Heads}
	all := append(append(append([]*layer{}, ptrs(n.Convs)...), &n.Hidden), ptrs(n.Heads)...)
	for _, l := range all {
		var err error
		if l.W, err = floats(l.W64); err != nil {
			return nil, err
		}
		if l.B, err = floats(l.B64); err != nil {
			return nil, err
		}
		l.W64, l.B64 = "", ""
	}
	for i, c := range n.Convs {
		if len(c.W) != c.Out*c.In*9 || len(c.B) != c.Out {
			return nil, fmt.Errorf("model %s: convolution %d has %d weights, want %d", n.Kind, i, len(c.W), c.Out*c.In*9)
		}
	}
	w, h := n.Width, n.Height
	for range n.Convs {
		w, h = w/2, h/2
	}
	if last := n.Convs[len(n.Convs)-1].Out; n.Hidden.In != last*w*h {
		return nil, fmt.Errorf("model %s: hidden layer takes %d inputs, the convolutions give %d", n.Kind, n.Hidden.In, last*w*h)
	}
	return n, nil
}

func ptrs(ls []layer) []*layer {
	out := make([]*layer, len(ls))
	for i := range ls {
		out[i] = &ls[i]
	}
	return out
}

func floats(s string) ([]float32, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b)%4 != 0 {
		return nil, fmt.Errorf("read model weights: %v", err)
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}

// forward runs the network on an image of Height x Width, channels first
// (RGB, 0..1), and returns each head's scores.
func (n *net) forward(x []float32) [][]float32 {
	c, h, w := 3, n.Height, n.Width
	for _, l := range n.Convs {
		x = convReLU(x, c, h, w, l)
		c = l.Out
		x, h, w = maxPool(x, c, h, w)
	}
	hidden := linear(x, n.Hidden)
	for i, v := range hidden {
		hidden[i] = max(v, 0)
	}
	out := make([][]float32, len(n.Heads))
	for i, head := range n.Heads {
		out[i] = linear(hidden, head)
	}
	return out
}

// convReLU is a 3x3 convolution with zero padding of 1, then ReLU.
func convReLU(x []float32, c, h, w int, l layer) []float32 {
	out := make([]float32, l.Out*h*w)
	for o := 0; o < l.Out; o++ {
		dst := out[o*h*w : (o+1)*h*w]
		for i := range dst {
			dst[i] = l.B[o]
		}
		for ci := 0; ci < c; ci++ {
			src := x[ci*h*w : (ci+1)*h*w]
			k := l.W[(o*c+ci)*9 : (o*c+ci)*9+9]
			for ky := 0; ky < 3; ky++ {
				for kx := 0; kx < 3; kx++ {
					wt := k[ky*3+kx]
					if wt == 0 {
						continue
					}
					dy, dx := ky-1, kx-1
					y0, y1 := max(0, -dy), min(h, h-dy)
					x0, x1 := max(0, -dx), min(w, w-dx)
					for y := y0; y < y1; y++ {
						row := dst[y*w : y*w+w]
						srow := src[(y+dy)*w : (y+dy)*w+w]
						for xx := x0; xx < x1; xx++ {
							row[xx] += wt * srow[xx+dx]
						}
					}
				}
			}
		}
		for i, v := range dst {
			dst[i] = max(v, 0)
		}
	}
	return out
}

// maxPool is 2x2 max pooling with stride 2, dropping an odd last row or column.
func maxPool(x []float32, c, h, w int) ([]float32, int, int) {
	oh, ow := h/2, w/2
	out := make([]float32, c*oh*ow)
	for ci := 0; ci < c; ci++ {
		src := x[ci*h*w:]
		dst := out[ci*oh*ow:]
		for y := 0; y < oh; y++ {
			for xx := 0; xx < ow; xx++ {
				a := src[2*y*w+2*xx]
				a = max(a, src[2*y*w+2*xx+1])
				a = max(a, src[(2*y+1)*w+2*xx])
				a = max(a, src[(2*y+1)*w+2*xx+1])
				dst[y*ow+xx] = a
			}
		}
	}
	return out, oh, ow
}

func linear(x []float32, l layer) []float32 {
	out := make([]float32, l.Out)
	for o := range out {
		row := l.W[o*l.In : (o+1)*l.In]
		s := l.B[o]
		for i, v := range x {
			s += row[i] * v
		}
		out[o] = s
	}
	return out
}

// argmax returns the best class and how sure the network is of it (softmax).
// softmax is the scores as probabilities.
func softmax(scores []float32) []float64 {
	top := slices.Max(scores)
	out := make([]float64, len(scores))
	var sum float64
	for i, s := range scores {
		out[i] = math.Exp(float64(s - top))
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

func argmax(scores []float32) (int, float64) {
	best := 0
	for i, s := range scores {
		if s > scores[best] {
			best = i
		}
	}
	var sum float64
	for _, s := range scores {
		sum += math.Exp(float64(s - scores[best]))
	}
	return best, 1 / sum
}
