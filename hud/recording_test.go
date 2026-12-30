package hud

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestRecordingRoundTrip(t *testing.T) {
	rec := Recording{Start: 90 * time.Second, FPS: 5, Reads: []Reading{
		{{Percent: -1, Stocks: -1, PercentSure: 0.99, StocksSure: 1, ShownSure: 0.99}, {Percent: -1, Stocks: -1, PercentSure: 1, StocksSure: 1, ShownSure: 1}},
		{{Percent: 0, Stocks: 3, PercentSure: 0.95, StocksSure: 0.97, ShownSure: 1, Guesses: []Guess{{0, 0.95}, {8, 0.03}}},
			{Percent: 123, Stocks: 1, PercentSure: 0.5, StocksSure: 0.9, ShownSure: 0.99, Guesses: []Guess{{123, 0.5}, {128, 0.4}, {1, 0.05}}}},
		{{Name: "CAPTAIN FALCON", NameSure: 0.9}, {Name: "1234", NameSure: 0.6}},
		{{Name: "CAPTAIN FALCON", NameSure: 0.8}, {Name: "", NameSure: 0}},
	}}
	var buf bytes.Buffer
	if err := WriteRecording(&buf, rec); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRecording(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != rec.Start || got.FPS != rec.FPS || len(got.Reads) != len(rec.Reads) {
		t.Fatalf("got %v at %v fps, %d reads; want %v, %v, %d", got.Start, got.FPS, len(got.Reads), rec.Start, rec.FPS, len(rec.Reads))
	}
	near := func(a, b float64) bool { return a == b }
	for i, r := range rec.Reads {
		for p, want := range r {
			s := got.Reads[i][p]
			if s.Percent != want.Percent || s.Stocks != want.Stocks || s.Name != want.Name || len(s.Guesses) != len(want.Guesses) ||
				!near(s.PercentSure, want.PercentSure) || !near(s.StocksSure, want.StocksSure) || !near(s.ShownSure, want.ShownSure) || !near(s.NameSure, want.NameSure) {
				t.Fatalf("frame %d side %d: got %+v, want %+v", i, p, s, want)
			}
			for j, g := range want.Guesses {
				if s.Guesses[j].Percent != g.Percent || !near(s.Guesses[j].P, g.P) {
					t.Fatalf("frame %d side %d guess %d: got %+v, want %+v", i, p, j, s.Guesses[j], g)
				}
			}
		}
	}
	if got.At(3) != 90*time.Second+600*time.Millisecond {
		t.Errorf("frame 3 at %v, want 1m30.6s", got.At(3))
	}
}

func TestRecordingNotOne(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteRecording(&buf, Recording{FPS: 5, Reads: make([]Reading, 3)}); err != nil {
		t.Fatal(err)
	}
	cut := buf.Bytes()[:buf.Len()-12]
	if _, err := ReadRecording(bytes.NewReader(cut)); err == nil {
		t.Error("read a recording cut short")
	}
	if _, err := ReadRecording(strings.NewReader("not gzip")); err == nil {
		t.Error("read a file that isn't a recording")
	}
}
