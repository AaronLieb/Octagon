package results

import (
	"reflect"
	"testing"
)

func TestCharacters(t *testing.T) {
	players := map[string]string{"e1": "p1", "e2": "p2"}
	for _, tt := range []struct {
		name string
		sets []GameSet
		want map[string][]Played
	}{
		{name: "no sets", want: map[string][]Played{}},
		{
			name: "most games first, across sets",
			sets: []GameSet{
				{Players: players, Games: []map[string]int{{"e1": 10, "e2": 30}, {"e1": 20, "e2": 30}}},
				{Players: map[string]string{"e9": "p1", "e3": "p3"}, Games: []map[string]int{{"e9": 20, "e3": 40}, {"e9": 20}}},
			},
			want: map[string][]Played{
				"p1": {{Character: 20, Games: 3}, {Character: 10, Games: 1}},
				"p2": {{Character: 30, Games: 2}},
				"p3": {{Character: 40, Games: 1}},
			},
		},
		{
			name: "level characters go by ID",
			sets: []GameSet{{Players: players, Games: []map[string]int{{"e1": 50}, {"e1": 7}}}},
			want: map[string][]Played{"p1": {{Character: 7, Games: 1}, {Character: 50, Games: 1}}},
		},
		{
			name: "a game with no character, or an entrant not in the set, counts for nobody",
			sets: []GameSet{{Players: players, Games: []map[string]int{{}, {"e1": 0, "e5": 9}}}},
			want: map[string][]Played{},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Characters(tt.sets); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSponsor(t *testing.T) {
	for _, tt := range []struct{ name, tag, want string }{
		{"TS | JDV", "JDV", "TS"},
		{"JDV", "JDV", ""},
		{"A | B | JDV", "JDV", "A | B"},
		{"", "JDV", ""},
		{"TS | Other", "JDV", ""},
	} {
		if got := Sponsor(tt.name, tt.tag); got != tt.want {
			t.Errorf("Sponsor(%q, %q) = %q, want %q", tt.name, tt.tag, got, tt.want)
		}
	}
}

func TestStandingKeepsTheEntrantsName(t *testing.T) {
	entrant := func(id, name, tag string) *Entrant { return &Entrant{ID: id, Name: name, PlayerID: "p" + id, Tag: tag} }
	sets := []Set{{ID: "1", Round: 1, State: stateCompleted, Winner: "1", Score: "TS | Ann 2 - Bo 0", Slots: [2]Slot{
		{PrereqType: "seed", Entrant: entrant("1", "TS | Ann", "Ann")}, {PrereqType: "seed", Entrant: entrant("2", "Bo", "Bo")},
	}}}
	names := map[string]string{}
	for _, s := range Compute(sets, nil, true) {
		names[s.Tag] = s.Name
	}
	if want := map[string]string{"Ann": "TS | Ann", "Bo": "Bo"}; !reflect.DeepEqual(names, want) {
		t.Errorf("got %v, want %v", names, want)
	}
}
