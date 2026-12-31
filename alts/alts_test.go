package alts

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/AaronLieb/octagon/config"
)

func TestSetRemembersEachPlayersCostumePerCharacter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, s := range []struct {
		player             string
		character, costume int
	}{{"10", 1302, 4}, {"10", 1766, 7}, {"20", 1302, 2}, {"20", 1302, 8}} {
		if err := Set(s.player, s.character, s.costume); err != nil {
			t.Fatal(err)
		}
	}
	got, err := All()
	if err != nil {
		t.Fatal(err)
	}
	want := Alts{"10": {1302: 4, 1766: 7}, "20": {1302: 8}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All() = %v, want %v", got, want)
	}
	for _, tt := range []struct {
		player    string
		character int
		want      int
	}{{"10", 1302, 4}, {"10", 1766, 7}, {"10", 1338, 1}, {"30", 1302, 1}} {
		if got := got.Of(tt.player, tt.character); got != tt.want {
			t.Errorf("Of(%s, %d) = %d, want %d", tt.player, tt.character, got, tt.want)
		}
	}
}

func TestSetDefaultForgetsTheChoice(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Set("10", 1302, 3); err != nil {
		t.Fatal(err)
	}
	if err := Set("10", 1302, Default); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(config.GetConfigPath(), file))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{}" {
		t.Errorf("alts.json = %s, want {}", data)
	}
}

func TestSetRefuses(t *testing.T) {
	for _, tt := range []struct {
		name               string
		character, costume int
		want               error
	}{
		{"an unknown character", 9999, 1, ErrUnknownCharacter},
		{"costume 0", 1302, 0, ErrNoCostume},
		{"costume 9", 1302, 9, ErrNoCostume},
		{"a Mii's second costume", 1311, 2, ErrNoCostume},
		{"Random's second costume", 1746, 2, ErrNoCostume},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if err := Set("10", tt.character, tt.costume); !errors.Is(err, tt.want) {
				t.Errorf("Set = %v, want %v", err, tt.want)
			}
			if _, err := os.Stat(filepath.Join(config.GetConfigPath(), file)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("saved a refused costume: %v", err)
			}
		})
	}
}

func TestCostumes(t *testing.T) {
	for character, want := range map[int]int{1302: 8, 1766: 8, 1311: 1, 1414: 1, 1415: 1, 1746: 1, 9999: 0} {
		if got := Costumes(character); got != want {
			t.Errorf("Costumes(%d) = %d, want %d", character, got, want)
		}
	}
}

func TestSetKeepsAnInvalidFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(config.GetConfigPath(), file)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Set("10", 1302, 3); err == nil {
		t.Error("Set saved over an invalid file")
	}
	if _, err := All(); err == nil {
		t.Error("All read an invalid file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{not json" {
		t.Errorf("alts.json = %s, want it untouched", data)
	}
}
