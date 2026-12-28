package stream

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AaronLieb/octagon/watcher"
)

// koTruth is a KO's percents in a video, checked by hand (tools/hud/truth).
type koTruth struct {
	at   time.Duration // when the watcher counts the stock lost
	side int
	// before is the loser's percent before the hit that took the stock;
	// ko the last shown before it vanished, -1 when too blurred to read.
	before, ko int
}

// matchWithin is how far a stock the watcher counts lost may be from a
// truth's time.
const matchWithin = 3 * time.Second

// readTruth reads a truth file: time,side,before,after a line, # comments.
func readTruth(path string) ([]koTruth, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open the truth file: %w", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comment = '#'
	r.FieldsPerRecord = 4
	var out []koTruth
	for line := 1; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		if rec[0] == "time" {
			continue
		}
		at, err := clock(rec[0])
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %w", path, rec[0], err)
		}
		t := koTruth{at: at, side: strings.Index("LR", rec[1])}
		if t.side < 0 || len(rec[1]) != 1 {
			return nil, fmt.Errorf("%s: side %q: want L or R", path, rec[1])
		}
		if t.before, err = strconv.Atoi(rec[2]); err != nil {
			return nil, fmt.Errorf("%s: before %q: %w", path, rec[2], err)
		}
		switch rec[3] {
		case "":
			t.ko = t.before // the hit added none
		case "?":
			t.ko = -1
		default:
			if t.ko, err = strconv.Atoi(rec[3]); err != nil {
				return nil, fmt.Errorf("%s: after %q: %w", path, rec[3], err)
			}
		}
		out = append(out, t)
	}
}

// koScore scores the KO percents the watcher reported against the truth.
type koScore struct {
	truth []koTruth
	lost  []lostStock
}

type lostStock struct {
	at  time.Duration
	e   watcher.Event
	got bool // matched to a truth
}

func (s *koScore) add(at time.Duration, e watcher.Event) {
	if e.Kind == watcher.StockLost {
		s.lost = append(s.lost, lostStock{at: at, e: e})
	}
}

// report prints how many KO percents were right, and the wrong ones.
func (s *koScore) report(w io.Writer) {
	var right, close, before, wrong, unread, missed, estimated, blurred int
	var notes []string
	for _, t := range s.truth {
		var l *lostStock
		for i := range s.lost {
			c := &s.lost[i]
			if !c.got && c.e.Side == t.side && (c.at-t.at).Abs() <= matchWithin {
				l = c
				break
			}
		}
		stamp := fmt.Sprintf("%s %c", stamp(t.at), "LR"[t.side])
		if l == nil {
			missed++
			notes = append(notes, stamp+": no stock lost")
			continue
		}
		l.got = true
		str := l.e.String
		if t.ko < 0 {
			blurred++
			continue
		}
		if str.Estimated {
			estimated++
		}
		switch d := str.To - t.ko; {
		case !str.On:
			unread++
			notes = append(notes, stamp+": no percent read")
		case d == 0:
			right++
		case d >= -2 && d <= 2:
			close++
			notes = append(notes, fmt.Sprintf("%s: %d%%, want %d%%", stamp, str.To, t.ko))
		case str.To == t.before:
			before++
			notes = append(notes, fmt.Sprintf("%s: %d%%, the percent before the KO hit, want %d%%", stamp, str.To, t.ko))
		default:
			wrong++
			notes = append(notes, fmt.Sprintf("%s: %d%%, want %d%%", stamp, str.To, t.ko))
		}
	}
	extra := 0
	for _, l := range s.lost {
		if !l.got {
			extra++
			notes = append(notes, fmt.Sprintf("%s %c: a stock lost at %d%%, not in the truth", stamp(l.at), "LR"[l.e.Side], l.e.String.To))
		}
	}
	scored := right + close + before + wrong + unread
	fmt.Fprintf(w, "\nKO percents: %d of %d right, %d within 2%%, %d the percent before the KO hit, %d wrong, %d unread (%d estimated)\n",
		right, scored, close, before, wrong, unread, estimated)
	fmt.Fprintf(w, "%d too blurred to check, %d KOs the watcher missed, %d stocks lost that aren't in the truth\n", blurred, missed, extra)
	for _, n := range notes {
		fmt.Fprintln(w, "  "+n)
	}
}
