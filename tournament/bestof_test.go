package tournament

import "testing"

func TestDefaultBestOf(t *testing.T) {
	tests := []struct {
		event string
		want  int
	}{
		{"ultimate-singles", 5},
		{"redemption-bracket", 3},
		{"squad-strike", 3},
		{"", 5},
	}
	for _, tt := range tests {
		if got := DefaultBestOf(Set{Event: tt.event}); got != tt.want {
			t.Errorf("DefaultBestOf(%q) = %d, want %d", tt.event, got, tt.want)
		}
	}
}
