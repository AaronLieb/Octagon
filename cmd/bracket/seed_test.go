package bracket

import "testing"

func TestEventToSeed(t *testing.T) {
	tests := []struct {
		event      string
		redemption bool
		want       string
		wantErr    bool
	}{
		{"", false, "ultimate-singles", false},
		{"", true, "redemption-bracket", false},
		{"squad-strike", false, "squad-strike", false},
		{"redemption-bracket", true, "redemption-bracket", false},
		{"squad-strike", true, "", true},
	}
	for _, tt := range tests {
		got, err := eventToSeed(tt.event, tt.redemption)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("eventToSeed(%q, %v) = %q, %v", tt.event, tt.redemption, got, err)
		}
	}
}
