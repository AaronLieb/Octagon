package tournament

import (
	"fmt"
	"testing"
)

func TestStreamOrder(t *testing.T) {
	on := func(id, state, stream int) Set { return Set{ID: id, State: state, Stream: Stream{ID: stream}} }
	tests := []struct {
		name   string
		sets   []Set
		stream int
		queue  []int
		want   string
	}{
		{"queue order", []Set{on(1, StateNotStarted, 5), on(2, StateNotStarted, 5), on(3, StateNotStarted, 5)}, 5, []int{3, 1, 2}, "[3 1 2]"},
		{"the set in progress first, then one called", []Set{on(1, StateNotStarted, 5), on(2, StateCalled, 5), on(3, StateInProgress, 5)}, 5, []int{1, 2, 3}, "[3 2 1]"},
		{"missing from the queue last", []Set{on(1, StateNotStarted, 5), on(2, StateNotStarted, 5)}, 5, []int{2}, "[2 1]"},
		{"other streams and finished sets left out", []Set{on(1, StateNotStarted, 6), on(2, StateCompleted, 5), on(3, StateNotStarted, 0), on(4, StateReady, 5)}, 5, nil, "[4]"},
		{"no stream", []Set{on(1, StateNotStarted, 0)}, 0, nil, "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ids []int
			for _, s := range StreamOrder(tt.sets, tt.stream, tt.queue) {
				ids = append(ids, s.ID)
			}
			if got := fmt.Sprint(ids); got != tt.want {
				t.Errorf("order = %s, want %s", got, tt.want)
			}
		})
	}
}
