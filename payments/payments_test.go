package payments

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/AaronLieb/octagon/config"
)

const slug = "tournament/octagon-1"

func expect(t *testing.T, slug string, want map[string]Payment) {
	t.Helper()
	got, err := ForTournament(slug)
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
	}{{slug, "1", Ten}, {slug, "2", Free}, {slug, "1", Fifteen}, {slug, "3", Unpaid}, {slug, "3", None}, {"tournament/octagon-2", "1", Unpaid}} {
		if err := Set(p.slug, p.id, p.payment); err != nil {
			t.Fatal(err)
		}
	}
	expect(t, slug, map[string]Payment{"1": Fifteen, "2": Free})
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
