package hud

import (
	"encoding/json"
	"image"
	_ "image/png"
	"math"
	"os"
	"testing"
)

// TestMatchesPyTorch runs the crop that tools/hud/export.py saved through
// the Go resize and network, and compares every score with PyTorch's.
func TestMatchesPyTorch(t *testing.T) {
	r, err := NewReader()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"percent", "stocks"} {
		t.Run(kind, func(t *testing.T) {
			n := r.percent
			if kind == "stocks" {
				n = r.stocks
			}
			img := readPNG(t, "testdata/"+kind+".png")
			var want struct{ Outputs [][]float32 }
			data, err := os.ReadFile("testdata/" + kind + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &want); err != nil {
				t.Fatal(err)
			}
			got := n.forward(input(img, img.Bounds(), n.Width, n.Height))
			for h := range want.Outputs {
				for i, w := range want.Outputs[h] {
					if math.Abs(float64(got[h][i]-w)) > 1e-3 {
						t.Errorf("head %d score %d = %v, PyTorch gives %v", h, i, got[h][i], w)
					}
				}
			}
		})
	}
}

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestAreaWeightsSumToOne(t *testing.T) {
	for _, c := range [][2]int{{222, 96}, {100, 44}, {128, 64}, {40, 20}, {111, 96}} {
		for o, ws := range areaWeights(c[0], c[1]) {
			var sum float64
			for _, w := range ws {
				sum += w.w
			}
			if math.Abs(sum-1) > 1e-9 {
				t.Errorf("%d to %d: pixel %d weights sum to %v", c[0], c[1], o, sum)
			}
		}
	}
}

func TestBoxScales(t *testing.T) {
	full := image.Rect(0, 0, 1920, 1080)
	if got := box(percentBox, 1, full); got != image.Rect(1237, 902, 1459, 1002) {
		t.Errorf("right percent box at 1080p = %v", got)
	}
	half := image.Rect(0, 0, 960, 540)
	if got := box(percentBox, 0, half); got != image.Rect(250, 451, 361, 501) {
		t.Errorf("left percent box at 540p = %v", got)
	}
}

// TestNamesMatchPyTorch reads the VS screen that tools/hud/names_export.py
// saved, and compares the names, and how sure of them, with PyTorch's.
func TestNamesMatchPyTorch(t *testing.T) {
	r, err := NewReader()
	if err != nil {
		t.Fatal(err)
	}
	img := readPNG(t, "testdata/names.png")
	var want []struct {
		Name string
		Sure float64
	}
	data, err := os.ReadFile("testdata/names.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	got := r.Read(img)
	for side, w := range want {
		if got[side].Name != w.Name || math.Abs(got[side].NameSure-w.Sure) > 1e-3 {
			t.Errorf("side %d: name %q, sure %v; PyTorch reads %q, sure %v", side, got[side].Name, got[side].NameSure, w.Name, w.Sure)
		}
	}
	if got[0].Name == "" || got[1].Name == "" {
		t.Errorf("names = %q, %q; want both read", got[0].Name, got[1].Name)
	}
}

// A frame without the VS screen names nobody.
func TestNamesNeedTheVSScreen(t *testing.T) {
	r, err := NewReader()
	if err != nil {
		t.Fatal(err)
	}
	img := readPNG(t, "testdata/percent.png") // the HUD, not the VS screen
	for side, s := range r.Read(img) {
		if s.Name != "" {
			t.Errorf("side %d named %q", side, s.Name)
		}
	}
}
