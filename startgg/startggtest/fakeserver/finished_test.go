package main

import (
	"context"
	"reflect"
	"testing"

	"github.com/AaronLieb/octagon/results"
)

func TestOctagon188IsFinishedWithCharacters(t *testing.T) {
	if err := fake.reset(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const slug = "tournament/octagon-188/event/ultimate-singles"
	event, err := results.Fetch(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	if !event.Finished || len(event.Standings) != 12 {
		t.Fatalf("finished %v with %d players, want a finished bracket of 12", event.Finished, len(event.Standings))
	}
	first, third := event.Standings[0], event.Standings[2]
	if first.Tag != "Rainshadow" || first.Name != "SEA | Rainshadow" || first.Status != results.Champion {
		t.Errorf("1st is %+v", first)
	}
	played, err := results.FetchCharacters(ctx, slug)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := played[first.PlayerID], []results.Played{{Character: 1766, Games: 10}, {Character: 1747, Games: 4}, {Character: 1453, Games: 2}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%s played %v, want %v", first.Tag, got, want)
	}
	if got, want := played[third.PlayerID], []results.Played{{Character: 1323, Games: 13}, {Character: 1405, Games: 6}}; third.Tag != "Ferryboat" || !reflect.DeepEqual(got, want) {
		t.Errorf("%s played %v, want %v", third.Tag, got, want)
	}

	redemption, err := results.Fetch(ctx, "tournament/octagon-188/event/redemption-bracket")
	if err != nil {
		t.Fatal(err)
	}
	if !redemption.Finished || len(redemption.Standings) != 4 || redemption.Standings[0].Tag != "Mossy" {
		t.Errorf("redemption: finished %v, %+v", redemption.Finished, redemption.Standings)
	}
}
