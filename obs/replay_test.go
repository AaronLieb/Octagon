package obs

import (
	"testing"
	"time"
)

func TestClipCursors(t *testing.T) {
	for _, tc := range []struct {
		name        string
		duration    float64
		clip        Clip
		lead        time.Duration
		start, stop float64
	}{
		{"whole file", 20000, Clip{}, 0, 0, 20000},
		{"its end", 20000, Clip{Last: 9 * time.Second}, 0, 11000, 20000},
		{"cut", 20000, Clip{Last: 9 * time.Second, Cut: 2500 * time.Millisecond}, 0, 11000, 17500},
		{"cut, leaving for the stinger", 20000, Clip{Last: 9 * time.Second, Cut: 2500 * time.Millisecond}, coverLead, 11000, 17000},
		{"longer than the file", 5000, Clip{Last: 9 * time.Second, Cut: time.Second}, 0, 0, 4000},
		{"cut past its start", 20000, Clip{Last: 3 * time.Second, Cut: 2900 * time.Millisecond}, coverLead, 17000, 17000},
	} {
		if got := startsAt(tc.duration, tc.clip); got != tc.start {
			t.Errorf("%s: starts at %v, want %v", tc.name, got, tc.start)
		}
		if got := leavesAt(tc.duration, tc.clip, tc.lead); got != tc.stop {
			t.Errorf("%s: leaves at %v, want %v", tc.name, got, tc.stop)
		}
	}
}
