package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func useTempConfig(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	aliasConfig = nil
	t.Cleanup(func() { aliasConfig = nil })
	dir := GetConfigPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriteJSONKeepsSymlinks(t *testing.T) {
	dir := useTempConfig(t)
	target := filepath.Join(t.TempDir(), "dotfiles.json")
	write(t, target, `[]`)
	link := filepath.Join(dir, "linked.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := WriteJSON("linked.json", []int{1}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the symlink was replaced: %v %v", info, err)
	}
	var got []int
	if err := ReadJSON("linked.json", &got); err != nil || len(got) != 1 {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestWriteJSONLeavesNoTempFiles(t *testing.T) {
	dir := useTempConfig(t)
	if err := WriteJSON("a.json", 1); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("config directory contains %v", entries)
	}
}

func TestBiases(t *testing.T) {
	useTempConfig(t)
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	for _, b := range []Bias{
		{PlayerID: "1", Ratio: 0.5, Expiration: &past},
		{PlayerID: "1", Ratio: 2, Expiration: &future},
		{PlayerID: "2", Ratio: 3},
	} {
		if err := SaveBias(b); err != nil {
			t.Fatal(err)
		}
	}
	// IDs arrive as float64 from start.gg and int from the command line.
	for id, want := range map[any]float64{1: 2, float64(2): 3, 3: 1} {
		if got := GetBiasForPlayer(id); got != want {
			t.Errorf("bias for %v = %v, want %v", id, got, want)
		}
	}
	if b, ok := ActiveBias(1); !ok || b.Ratio != 2 {
		t.Errorf("ActiveBias(1) = %+v, %v; want the unexpired one", b, ok)
	}
	if _, ok := ActiveBias(3); ok {
		t.Error("ActiveBias(3) found a bias for a player without one")
	}
}

func TestBiasReplaceAndDelete(t *testing.T) {
	useTempConfig(t)
	for _, b := range []Bias{
		{PlayerID: "1", Name: "Alice", Ratio: 1.2},
		{PlayerID: "2", Name: "Bob", Ratio: 0.8},
		{PlayerID: "1", Name: "Alice", Ratio: 1.5, Reason: "won a regional"},
	} {
		if err := SaveBias(b); err != nil {
			t.Fatal(err)
		}
	}
	got := ActiveBiases()
	if len(got) != 2 || got[0].PlayerID != "2" || got[1].Ratio != 1.5 || got[1].Name != "Alice" {
		t.Fatalf("biases = %+v, want Bob's, then Alice's latest", got)
	}
	if err := DeleteBias("2"); err != nil {
		t.Fatal(err)
	}
	if err := DeleteBias("2"); !errors.Is(err, ErrNoBias) {
		t.Errorf("deleting twice: err = %v", err)
	}
	if got := ActiveBiases(); len(got) != 1 || got[0].PlayerID != "1" {
		t.Errorf("after delete: %+v", got)
	}
}

// Regression: a typo in the file used to make the next save erase everything.
func TestSaveBiasKeepsInvalidFile(t *testing.T) {
	path := filepath.Join(useTempConfig(t), BiasFile)
	write(t, path, `[{"playerId":"1",}]`)
	if err := SaveBias(Bias{PlayerID: "2", Ratio: 1}); err == nil {
		t.Error("expected an error")
	}
	if got, _ := os.ReadFile(path); string(got) != `[{"playerId":"1",}]` {
		t.Errorf("file was overwritten with %s", got)
	}
}

func TestResolveAlias(t *testing.T) {
	write(t, filepath.Join(useTempConfig(t), AliasFile), `{"10":"20"}`)
	if got := ResolveAlias(float64(10)); got != 20 {
		t.Errorf("alias = %v (%T), want 20", got, got)
	}
	if got := ResolveAlias(float64(11)); got != float64(11) {
		t.Errorf("unaliased ID = %v", got)
	}
}

func TestResolveAliasWithoutFile(t *testing.T) {
	useTempConfig(t)
	if got := ResolveAlias(5); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
