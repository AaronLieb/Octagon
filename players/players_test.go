package players

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/AaronLieb/octagon/startgg/startggtest"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func get(t *testing.T, id string) Player {
	t.Helper()
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(p Player) bool { return p.ID == id })
	if i < 0 {
		t.Fatalf("player %s not saved", id)
	}
	return all[i]
}

func TestRecord(t *testing.T) {
	type entered struct {
		n                int
		tag, current     string
		wantTag          string
		wantAliases      []string
		wantOctagonCount int
	}
	tests := []struct {
		name  string
		steps []entered
	}{
		{"new player", []entered{{190, "Alice", "Alice", "Alice", nil, 1}}},
		{"same tag every week", []entered{
			{190, "Alice", "Alice", "Alice", nil, 1},
			{191, "Alice", "Alice", "Alice", nil, 2},
			{191, "Alice", "Alice", "Alice", nil, 2},
		}},
		{"changes tag on start.gg", []entered{
			{190, "Alice", "Alice", "Alice", nil, 1},
			{191, "Alicia", "Alicia", "Alicia", []string{"Alice"}, 2},
			{192, "Ali", "Ali", "Ali", []string{"Alice", "Alicia"}, 3},
		}},
		{"history read after a tag change", []entered{
			{101, "albanian alien", "greek certified", "greek certified", []string{"albanian alien"}, 1},
			{102, "greek certified", "greek certified", "greek certified", []string{"albanian alien"}, 2},
		}},
		{"changes back to an old tag", []entered{
			{190, "Alice", "Alice", "Alice", nil, 1},
			{191, "Alicia", "Alicia", "Alicia", []string{"Alice"}, 2},
			{192, "Alice", "Alice", "Alice", []string{"Alicia"}, 3},
		}},
		{"current tag unknown: the latest Octagon's tag wins", []entered{
			{191, "Alicia", "", "Alicia", nil, 1},
			{190, "Alice", "", "Alicia", []string{"Alice"}, 2},
			{192, "Ali", "", "Ali", []string{"Alice", "Alicia"}, 3},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t)
			for i, s := range tt.steps {
				if err := Record(s.n, []Entry{{ID: "1", Tag: s.tag, Current: s.current}}); err != nil {
					t.Fatal(err)
				}
				p := get(t, "1")
				if p.Tag != s.wantTag || !slices.Equal(p.Aliases, s.wantAliases) || len(p.Octagons) != s.wantOctagonCount {
					t.Errorf("step %d: got %+v, want tag %q, aliases %q, %d Octagons", i, p, s.wantTag, s.wantAliases, s.wantOctagonCount)
				}
			}
		})
	}
}

func TestRecordSkipsUnknown(t *testing.T) {
	isolate(t)
	if err := Record(1, []Entry{{ID: "", Tag: "Guest"}, {ID: "2", Tag: ""}}); err != nil {
		t.Fatal(err)
	}
	if all, _ := All(); len(all) != 0 {
		t.Errorf("saved %v, want nobody", all)
	}
}

func seed(t *testing.T) {
	t.Helper()
	isolate(t)
	for n, entries := range map[int][]Entry{
		190: {{ID: "1", Tag: "Alice"}, {ID: "2", Tag: "Bob"}, {ID: "3", Tag: "Malice"}},
		191: {{ID: "1", Tag: "Alice"}, {ID: "2", Tag: "Robert", Current: "Robert"}},
		192: {{ID: "1", Tag: "Alice"}},
	} {
		if err := Record(n, entries); err != nil {
			t.Fatal(err)
		}
	}
}

func ids(players []Player) string {
	var out []string
	for _, p := range players {
		out = append(out, p.ID)
	}
	return strings.Join(out, ",")
}

func TestSearch(t *testing.T) {
	seed(t)
	tests := []struct{ text, want string }{
		{"alice", "1,3"}, // Alice starts with it, then Malice
		{"lice", "1,3"},  // neither starts with it: most Octagons first
		{"MAL", "3"},     // case is ignored
		{"bob", "2"},     // an alias
		{"rob", "2"},     // the new tag
		{"  ", ""},       // nothing to search
		{"zelda", ""},    // nobody
		{"e", "1,2,3"},   // most Octagons first
	}
	for _, tt := range tests {
		got, err := Search(tt.text)
		if err != nil {
			t.Fatal(err)
		}
		if ids(got) != tt.want {
			t.Errorf("Search(%q) = %s, want %s", tt.text, ids(got), tt.want)
		}
	}
}

// A one-character tag is found first, ahead of tags that start with it.
func TestSearchExactFirst(t *testing.T) {
	isolate(t)
	if err := Record(193, []Entry{{ID: "4", Tag: "10x"}, {ID: "5", Tag: "Gen1us"}, {ID: "6", Tag: "1"}, {ID: "7", Tag: "Ness!", Current: "Ness!"}}); err != nil {
		t.Fatal(err)
	}
	if err := Record(192, []Entry{{ID: "7", Tag: "1"}}); err != nil {
		t.Fatal(err)
	}
	if got := ids(must(Search("1"))); got != "7,6,4,5" {
		t.Errorf(`Search("1") = %s, want 7,6,4,5`, got)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestFind(t *testing.T) {
	isolate(t)
	if _, err := Find("anyone"); !errors.Is(err, ErrEmpty) {
		t.Errorf("Find with no players = %v, want ErrEmpty", err)
	}
	seed(t)
	tests := []struct{ name, want string }{
		{"alice", "1"},
		{"Alcie", "1"},  // a typo
		{"bob", "2"},    // an alias
		{"Robert", "2"}, // the tag
	}
	for _, tt := range tests {
		got, err := Find(tt.name)
		if err != nil || got.ID != tt.want {
			t.Errorf("Find(%q) = %v, %v; want player %s", tt.name, got.ID, err, tt.want)
		}
	}
	if got, err := Find("completely different"); err == nil {
		t.Errorf("Find found %v, want an error", got)
	}
}

func TestNumber(t *testing.T) {
	tests := []struct {
		name string
		want int
		ok   bool
	}{
		{"Octagon #193", 193, true},
		{"Octagon #5 (rescheduled)", 5, true},
		{"The Octagon", 0, false},
		{"Not Octagon #3", 0, false},
	}
	for _, tt := range tests {
		if got, ok := Number(tt.name); got != tt.want || ok != tt.ok {
			t.Errorf("Number(%q) = %d, %v; want %d, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func participants(name string, tags ...string) string {
	var nodes []string
	for i, tag := range tags {
		nodes = append(nodes, fmt.Sprintf(`{"id":%d,"gamerTag":%q,"player":{"id":%d,"gamerTag":%q},"events":[]}`, 100+i, tag, i+1, strings.ToUpper(tag)))
	}
	return fmt.Sprintf(`{"tournament":{"id":1,"name":%q,"slug":"tournament/x","events":[],"participants":{"pageInfo":{"totalPages":1},"nodes":[%s]}}}`, name, strings.Join(nodes, ","))
}

func TestSync(t *testing.T) {
	isolate(t)
	pause = 0
	t.Cleanup(func() { pause = 1e9 })
	tournaments := map[string]string{
		"octagon-10": participants("Octagon #10", "alice", "bob"),
		// Recreated: the first slug is an empty placeholder.
		"octagon-11":   participants("Octagon #11"),
		"octagon-11-1": participants("Something else", "mallory"),
		"octagon-11-2": participants("Octagon #11", "alice"),
		// octagon-12 wasn't run.
	}
	fake := startggtest.Install(t, map[string]startggtest.Handler{
		"GetParticipants": func(vars map[string]any) (string, error) {
			if body, ok := tournaments[vars["slug"].(string)]; ok {
				return body, nil
			}
			return `{"tournament":null}`, nil
		},
	})
	recorded, err := Sync(context.Background(), 10, 12)
	if err != nil || recorded != 2 {
		t.Fatalf("Sync = %d, %v; want 2 recorded", recorded, err)
	}
	all, _ := All()
	if ids(all) != "1,2" {
		t.Errorf("saved %s, want players 1,2", ids(all))
	}
	alice := get(t, "1")
	if alice.Tag != "ALICE" || !slices.Equal(alice.Aliases, []string{"alice"}) || !slices.Equal(alice.Octagons, []int{10, 11}) {
		t.Errorf("alice = %+v", alice)
	}
	if n := len(fake.Calls("GetParticipants")); n != 1+3+4 {
		t.Errorf("%d requests, want 8", n)
	}
}
