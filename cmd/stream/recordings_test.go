package stream

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The watcher's accuracy on whole VODs, replayed from their reads.
//
// testdata/<vod>.reads.gz is every frame's read of a VOD in media/, saved
// once with
//
//	go run . stream test --save-reads cmd/stream/testdata/<vod>.reads.gz media/<vod>.mp4
//
// (half an hour for SS203: reading frames is the slow part). The test
// replays it through the tracker and its percent decoders, as `octagon
// stream test --truth tools/hud/truth/<vod>.csv` would the video, in
// seconds, and checks the output against testdata/<vod>.golden.txt: every
// game, who won it with how many stocks, each stock lost and its KO
// percent, and the KO percents' score against the truth.
//
// A change to watcher/ that changes any of it fails the test. If the change
// is meant, look over the diff and rewrite the golden files:
//
//	go test ./cmd/stream -run Golden -update
//
// The floors below hold even then: lowering one is a decision, made here.
// A change to hud/'s networks changes the reads: save them again from the
// videos, then update the golden files.
var update = flag.Bool("update", false, "rewrite testdata/*.golden.txt from the watcher as it is")

var recordings = []struct {
	vod string
	// games is how many games the watcher must find won, and buttonChecks
	// how many it drops as button checks; unclear how many it may leave to
	// a TO.
	games, buttonChecks, unclear int
	// right is the fewest KO percents that must be right; missed and extra
	// the most KOs in the truth it may miss, and stocks lost that aren't in it.
	right, missed, extra int
}{
	{vod: "ss203", games: 49, buttonChecks: 1, unclear: 0, right: 206, missed: 0, extra: 0},
	{vod: "ult32", games: 5, buttonChecks: 0, unclear: 0, right: 23, missed: 0, extra: 0},
}

var (
	scoreLine = regexp.MustCompile(`(?m)^KO percents: (\d+) of (\d+) right`)
	missLine  = regexp.MustCompile(`(?m)^(\d+) too blurred to check, (\d+) KOs the watcher missed, (\d+) stocks lost that aren't in the truth`)
)

func TestRecordingsGolden(t *testing.T) {
	for _, r := range recordings {
		t.Run(r.vod, func(t *testing.T) {
			t.Parallel()
			truth, err := readTruth(filepath.Join("..", "..", "tools", "hud", "truth", r.vod+".csv"))
			if err != nil {
				t.Fatal(err)
			}
			rec, err := loadRecording(filepath.Join("testdata", r.vod+".reads.gz"))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			run := testRun{out: &out, timer: 7 * time.Minute, score: &koScore{truth: truth}}
			began := time.Now()
			run.replay(rec)
			run.finish()
			got := out.String()

			m := scoreLine.FindStringSubmatch(got)
			n := missLine.FindStringSubmatch(got)
			if m == nil || n == nil {
				t.Fatalf("no score in the output:\n%s", got)
			}
			right, missed, extra := atoi(m[1]), atoi(n[2]), atoi(n[3])
			games, checks, unclear := strings.Count(got, "  GAME: "), strings.Count(got, "  BUTTON CHECK"), strings.Count(got, "  UNCLEAR: ")
			t.Logf("%d frames in %v: %d games won, %d button checks, %d unclear; KO percents %s of %s right, %d missed, %d not in the truth",
				len(rec.Reads), time.Since(began).Round(time.Millisecond), games, checks, unclear, m[1], m[2], missed, extra)
			if games != r.games {
				t.Errorf("%d games won, want %d", games, r.games)
			}
			if checks != r.buttonChecks {
				t.Errorf("%d button checks, want %d", checks, r.buttonChecks)
			}
			if unclear > r.unclear {
				t.Errorf("%d games unclear, want at most %d", unclear, r.unclear)
			}
			if right < r.right {
				t.Errorf("%d KO percents right, want at least %d", right, r.right)
			}
			if missed > r.missed {
				t.Errorf("%d KOs missed, want at most %d", missed, r.missed)
			}
			if extra > r.extra {
				t.Errorf("%d stocks lost not in the truth, want at most %d", extra, r.extra)
			}

			golden := filepath.Join("testdata", r.vod+".golden.txt")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (go test ./cmd/stream -run Golden -update writes it)", err)
			}
			if d := lineDiff(string(want), got); d != "" {
				t.Errorf("the watcher's output on %s changed (- golden, + now); if meant, go test ./cmd/stream -run Golden -update:\n%s", r.vod, d)
			}
		})
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// lineDiff shows the lines of a and b that differ, or "" if none do: a
// line only in a with -, only in b with +, matched by a longest common
// subsequence, at most 60 of them.
func lineDiff(a, b string) string {
	if a == b {
		return ""
	}
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	// lcs[i][j] is the longest common subsequence of x[i:] and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out strings.Builder
	shown := 0
	note := func(sign byte, line string) {
		if shown++; shown <= 60 {
			fmt.Fprintf(&out, "%c %s\n", sign, line)
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			i++
			j++
		case i < len(x) && (j == len(y) || lcs[i+1][j] >= lcs[i][j+1]):
			note('-', x[i])
			i++
		default:
			note('+', y[j])
			j++
		}
	}
	if shown > 60 {
		fmt.Fprintf(&out, "… and %d more\n", shown-60)
	}
	return out.String()
}
