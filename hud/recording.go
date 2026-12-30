package hud

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

// A Recording is every frame's read of a video, as `octagon stream test
// --save-reads` saves it. Reading the frames is the slow part, so tests
// replay a recording through the watcher in seconds (cmd/stream's
// TestRecordingsGolden).
type Recording struct {
	// Start is where in the video the first frame is, and FPS how many
	// frames were read a second: frame n is at Start + n/FPS.
	Start time.Duration
	FPS   float64
	Reads []Reading
}

// At is when frame n is in the video.
func (r Recording) At(n int) time.Duration {
	return r.Start + time.Duration(float64(n)/r.FPS*float64(time.Second))
}

// recordingMagic starts a saved recording, with its version.
const recordingMagic = "octagon-reads 1\n"

// A recording is saved in columns, one after another, which gzip packs far
// smaller than frame by frame: whole numbers as varints, and surenesses
// exactly, as float64s split into 8 planes of bytes, most significant
// first. Rounding them changes what the watcher makes of a VOD: the
// percent decoder's runs tie, and the least change in a likelihood picks
// another (SS203 at 1:13, rounded to 2^-30).
const (
	colPercent = iota
	colStocks
	colName
	colGuessCount
	colGuess
	intCols // how many columns of whole numbers

	colPercentSure = iota - intCols - 1
	colStocksSure
	colShownSure
	colNameSure
	colGuessP
	floatCols
)

// WriteRecording saves a recording, gzipped.
func WriteRecording(w io.Writer, rec Recording) error {
	var cols [intCols]bytes.Buffer
	var sures [floatCols][]uint64
	uvarint := func(c int, v uint64) { cols[c].Write(binary.AppendUvarint(nil, v)) }
	sure := func(c int, p float64) { sures[c] = append(sures[c], math.Float64bits(p)) }
	names := map[string]int{"": 0}
	for _, r := range rec.Reads {
		for _, s := range r {
			if s.Percent < -1 || s.Stocks < -1 {
				return fmt.Errorf("save a recording: a percent of %d, %d stocks", s.Percent, s.Stocks)
			}
			uvarint(colPercent, uint64(s.Percent+1))
			uvarint(colStocks, uint64(s.Stocks+1))
			sure(colPercentSure, s.PercentSure)
			sure(colStocksSure, s.StocksSure)
			sure(colShownSure, s.ShownSure)
			// A name: its number among those seen so far (0 for none), or
			// for a new one, one more and the name itself.
			n, ok := names[s.Name]
			if !ok {
				n = len(names)
				names[s.Name] = n
			}
			uvarint(colName, uint64(n))
			if !ok {
				uvarint(colName, uint64(len(s.Name)))
				cols[colName].WriteString(s.Name)
			}
			if s.Name != "" {
				sure(colNameSure, s.NameSure)
			}
			uvarint(colGuessCount, uint64(len(s.Guesses)))
			for _, g := range s.Guesses {
				if g.Percent < 0 {
					return fmt.Errorf("save a recording: a guess of %d%%", g.Percent)
				}
				uvarint(colGuess, uint64(g.Percent))
				sure(colGuessP, g.P)
			}
		}
	}

	z, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	head := []byte(recordingMagic)
	head = binary.AppendVarint(head, int64(rec.Start))
	head = binary.LittleEndian.AppendUint64(head, math.Float64bits(rec.FPS))
	head = binary.AppendUvarint(head, uint64(len(rec.Reads)))
	for _, c := range cols {
		head = binary.AppendUvarint(head, uint64(c.Len())) //nolint:gosec // a length
	}
	for _, c := range sures {
		head = binary.AppendUvarint(head, uint64(len(c)))
	}
	body := [][]byte{head}
	for _, c := range cols {
		body = append(body, c.Bytes())
	}
	for _, c := range sures {
		for shift := 56; shift >= 0; shift -= 8 {
			plane := make([]byte, len(c))
			for i, v := range c {
				plane[i] = byte(v >> shift) //nolint:gosec // one byte of v, on purpose
			}
			body = append(body, plane)
		}
	}
	for _, b := range body {
		if _, err := z.Write(b); err != nil {
			return fmt.Errorf("save a recording: %w", err)
		}
	}
	if err := z.Close(); err != nil {
		return fmt.Errorf("save a recording: %w", err)
	}
	return nil
}

// ReadRecording reads a recording WriteRecording saved.
func ReadRecording(r io.Reader) (Recording, error) {
	var rec Recording
	z, err := gzip.NewReader(r)
	if err != nil {
		return rec, fmt.Errorf("read a recording: %w", err)
	}
	in := bufio.NewReader(z)
	magic := make([]byte, len(recordingMagic))
	if _, err := io.ReadFull(in, magic); err != nil || string(magic) != recordingMagic {
		return rec, errors.New("read a recording: not one saved by this version of octagon stream test --save-reads")
	}
	var bad error
	fail := func(err error) {
		if err != nil && bad == nil {
			bad = fmt.Errorf("read a recording: cut short: %w", err)
		}
	}
	headVarint := func() uint64 {
		v, err := binary.ReadUvarint(in)
		fail(err)
		return v
	}
	start, err := binary.ReadVarint(in)
	fail(err)
	rec.Start = time.Duration(start)
	var fps [8]byte
	_, err = io.ReadFull(in, fps[:])
	fail(err)
	rec.FPS = math.Float64frombits(binary.LittleEndian.Uint64(fps[:]))
	frames := headVarint()
	var sizes [intCols + floatCols]uint64
	for i := range sizes {
		sizes[i] = headVarint()
	}
	if bad != nil {
		return rec, bad
	}
	var cols [intCols]*bytes.Reader
	for i := range cols {
		b := make([]byte, sizes[i])
		_, err := io.ReadFull(in, b)
		fail(err)
		cols[i] = bytes.NewReader(b)
	}
	var sures [floatCols][]uint64
	for i := range sures {
		n := sizes[intCols+i]
		sures[i] = make([]uint64, n)
		plane := make([]byte, n)
		for shift := 56; shift >= 0; shift -= 8 {
			_, err := io.ReadFull(in, plane)
			fail(err)
			for j, b := range plane {
				sures[i][j] |= uint64(b) << shift
			}
		}
	}
	if bad != nil {
		return rec, bad
	}

	uvarint := func(c int) int {
		v, err := binary.ReadUvarint(cols[c])
		fail(err)
		if v > math.MaxInt32 {
			fail(fmt.Errorf("a value of %d is too big for a recording", v))
			return 0
		}
		return int(v)
	}
	var next [floatCols]int
	sure := func(c int) float64 {
		if next[c] >= len(sures[c]) {
			fail(io.ErrUnexpectedEOF)
			return 0
		}
		next[c]++
		return math.Float64frombits(sures[c][next[c]-1])
	}
	names := []string{""}
	rec.Reads = make([]Reading, frames)
	for i := range rec.Reads {
		for p := range rec.Reads[i] {
			s := &rec.Reads[i][p]
			s.Percent = uvarint(colPercent) - 1
			s.Stocks = uvarint(colStocks) - 1
			s.PercentSure = sure(colPercentSure)
			s.StocksSure = sure(colStocksSure)
			s.ShownSure = sure(colShownSure)
			n := uvarint(colName)
			if n == len(names) {
				b := make([]byte, uvarint(colName))
				_, err := io.ReadFull(cols[colName], b)
				fail(err)
				names = append(names, string(b))
			}
			if n > len(names) {
				return rec, fmt.Errorf("read a recording: name %d of %d", n, len(names))
			}
			if s.Name = names[n]; s.Name != "" {
				s.NameSure = sure(colNameSure)
			}
			if k := uvarint(colGuessCount); k > 0 {
				s.Guesses = make([]Guess, k)
				for j := range s.Guesses {
					s.Guesses[j] = Guess{Percent: uvarint(colGuess), P: sure(colGuessP)}
				}
			}
			if bad != nil {
				return rec, bad
			}
		}
	}
	return rec, nil
}
