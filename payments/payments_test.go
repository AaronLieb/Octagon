package payments

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/AaronLieb/octagon/config"
)

const slug = "tournament/octagon-1"

func expect(t *testing.T, slug string, want map[string]Payment) {
	t.Helper()
	records, err := ForTournament(slug)
	got := map[string]Payment{}
	for id, r := range records {
		got[id] = r.Payment
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("%s = %v, %v; want %v", slug, got, err, want)
	}
}

func TestSet(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	expect(t, slug, nil)
	for _, p := range []struct {
		slug, id string
		payment  Payment
	}{{slug, "1", Ten}, {slug, "2", Free}, {slug, "1", Fifteen}, {slug, "3", Unpaid}, {slug, "3", None}, {slug, "4", Five}, {"tournament/octagon-2", "1", Unpaid}} {
		if err := Set(p.slug, p.id, p.payment); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, slug, map[string]Payment{"1": Fifteen, "2": Free, "4": Five})
	expect(t, "tournament/octagon-2", map[string]Payment{"1": Unpaid})
}

func TestSetRejects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, p := range [][3]string{{"octagon", "1", "10"}, {slug, "", "10"}, {slug, "1", "20"}} {
		if err := Set(p[0], p[1], Payment(p[2])); err == nil {
			t.Errorf("Set(%q) succeeded", p)
		}
	}
	expect(t, slug, nil)
}

func TestSetKeepsConcurrentChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	want := map[string]Payment{}
	var wg sync.WaitGroup
	for i := range 20 {
		id := fmt.Sprint(i)
		want[id] = Ten
		wg.Go(func() {
			if err := Set(slug, id, Ten); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	expect(t, slug, want)
}

func TestSetNotes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(SetNotes(slug, "1", "  left a controller \n"))
	must(Set(slug, "1", Ten))
	must(Set(slug, "2", Free))
	must(Set(slug, "1", None)) // undoing a check-in keeps the notes
	must(SetNotes(slug, "2", "volunteer"))
	must(SetNotes(slug, "2", ""))

	got, err := ForTournament(slug)
	want := map[string]Record{"1": {Notes: "left a controller"}, "2": {Payment: Free}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	must(SetNotes(slug, "1", ""))
	if got, _ := ForTournament(slug); len(got) != 1 {
		t.Errorf("got %v, want the empty record gone", got)
	}
	must(SetNotes(slug, "3", strings.Repeat("é", maxNotes)))
	if err := SetNotes(slug, "3", strings.Repeat("é", maxNotes+1)); err == nil {
		t.Error("saved notes that are too long")
	}
}

func TestSetSetup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(SetSetup(slug, "1", true))
	must(Set(slug, "1", Ten))
	must(SetNotes(slug, "1", "Switch 2"))
	must(SetSetup(slug, "2", true))
	must(SetSetup(slug, "3", true))
	must(SetSetup(slug, "3", false))
	must(SetSetup("tournament/octagon-2", "1", true))

	got, err := ForTournament(slug)
	want := map[string]Record{"1": {Payment: Ten, Notes: "Switch 2", Setup: true}, "2": {Setup: true}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
	must(Set(slug, "1", None)) // undoing a check-in keeps the setup
	if got, _ := ForTournament(slug); got["1"] != (Record{Notes: "Switch 2", Setup: true}) {
		t.Errorf("got %v after undoing the check-in", got["1"])
	}
	if err := SetSetup("octagon", "1", true); err == nil {
		t.Error("saved a setup under a short slug")
	}
	data, err := os.ReadFile(filepath.Join(config.GetConfigPath(), file))
	if err != nil || !strings.Contains(string(data), `"2": {`+"\n"+`      "setup": true`) {
		t.Errorf("file holds %s, %v", data, err)
	}
}

// Records saved as a bare payment, before notes, must still load.
func TestReadsTheOldFormat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := config.WriteJSON(file, map[string]map[string]string{slug: {"1": "15", "2": "unpaid"}}); err != nil {
		t.Fatal(err)
	}
	if err := SetNotes(slug, "2", "pays next week"); err != nil {
		t.Fatal(err)
	}
	got, err := ForTournament(slug)
	want := map[string]Record{"1": {Payment: Fifteen}, "2": {Payment: Unpaid, Notes: "pays next week"}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

func TestUnreadableFileIsNotOverwritten(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(config.GetConfigPath(), file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Set(slug, "1", Ten); err == nil {
		t.Error("Set succeeded")
	}
	if _, err := ForTournament(slug); err == nil {
		t.Error("ForTournament succeeded")
	}
	if data, _ := os.ReadFile(path); string(data) != "{oops" {
		t.Errorf("file is now %q", data)
	}
}
