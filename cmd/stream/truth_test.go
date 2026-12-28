package stream

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/watcher"
)

func TestKOScore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "truth.csv")
	os.WriteFile(path, []byte(`# a comment
time,side,before,after
0:01:20,L,121,140
0:01:58,R,128,?
0:02:52,L,130,
0:03:28,R,148,163
0:04:36,R,94,109
0:05:00,L,50,60
`), 0o600)
	truth, err := readTruth(path)
	if err != nil {
		t.Fatal(err)
	}
	s := koScore{truth: truth}
	lost := func(at string, side, to int, estimated bool) {
		d, _ := clock(at)
		s.add(d, watcher.Event{Kind: watcher.StockLost, Side: side, String: watcher.String{On: true, To: to, Estimated: estimated}})
	}
	lost("1:21", 0, 140, false) // right, a second off
	lost("1:58", 1, 151, true)  // blurred: not scored
	lost("2:52", 0, 130, false) // right: the hit added none
	lost("3:28", 1, 148, false) // the percent before the KO hit
	lost("4:36", 1, 108, true)  // within 2%
	lost("4:40", 0, 60, false)  // not in the truth
	// 5:00 is missed.
	var out bytes.Buffer
	s.report(&out)
	for _, want := range []string{
		"KO percents: 2 of 4 right, 1 within 2%, 1 the percent before the KO hit, 0 wrong, 0 unread (1 estimated)",
		"1 too blurred to check, 1 KOs the watcher missed, 1 stocks lost that aren't in the truth",
		"0:03:28 R: 148%, the percent before the KO hit, want 163%",
		"0:05:00 L: no stock lost",
		"0:04:40 L: a stock lost at 60%, not in the truth",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}
}
