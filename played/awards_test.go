package played

import (
	"testing"
	"time"

	"github.com/AaronLieb/octagon/awards"
	"github.com/AaronLieb/octagon/config"
)

func TestImportCountsDownloadedOctagonsOnce(t *testing.T) {
	isolate(t)
	night := at(100)
	octagon := awards.Tournament{Version: 2, Number: 150, StartAt: night, Events: []awards.Event{{Kind: awards.Singles, Sets: []awards.Set{{
		ID: "5", CompletedAt: night,
		Entrants: []awards.Entrant{{ID: "e1", PlayerID: "1"}, {ID: "e2", PlayerID: "2"}},
		Games: []awards.Game{
			{Order: 1, Characters: map[string]int{"e1": fox, "e2": marth}},
			{Order: 2, Characters: map[string]int{"e1": falco, "e2": marth}},
		},
	}}}}}
	if err := config.WriteJSON(awards.Dir+"/octagon-150.json", octagon); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		n, err := Import()
		if err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Errorf("counted %d sets, want %d", n, want)
		}
	}
	now = func() time.Time { return night }
	o, _ := Of(2)
	if o.weights[marth] != 2 {
		t.Errorf("player 2's weights %v, want two games of Marth", o.weights)
	}
}

// Without downloaded Octagons there is nothing to import.
func TestImportWithoutOctagons(t *testing.T) {
	isolate(t)
	if n, err := Import(); n != 0 || err != nil {
		t.Errorf("Import = %d, %v", n, err)
	}
}
