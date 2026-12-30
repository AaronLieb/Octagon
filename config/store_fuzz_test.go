package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// FuzzSaveBiasKeepsUnreadableFile checks that saving or deleting a bias
// never writes over a bias file it can't read: whatever is in it, either it
// parses and the change is saved, or the change fails and the file is as it
// was, for the TO to fix by hand.
func FuzzSaveBiasKeepsUnreadableFile(f *testing.F) {
	for _, s := range []string{
		`[]`, `null`, ``, `[{"playerId":"1","spr":1,"reason":"r"}]`, `[{"playerId":"1","spr":1}`,
		`{}`, `[1]`, `[{"spr":"1"}]`, `[] []`, `[{"playerId":"2","spr":2,"expiration":"yesterday"}]`,
		`[{"playerId":"1","spr":1,"expiration":"2000-01-01T00:00:00Z"}]`,
	} {
		f.Add([]byte(s), true)
		f.Add([]byte(s), false)
	}
	f.Setenv("HOME", f.TempDir())
	dir := GetConfigPath()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.Fatal(err)
	}
	path := dir + BiasFile
	f.Fuzz(func(t *testing.T, file []byte, save bool) {
		if err := os.WriteFile(path, file, 0o644); err != nil {
			t.Fatal(err)
		}
		var parsed []Bias
		readable := json.Unmarshal(file, &parsed) == nil // an empty file too is an error
		var err error
		if save {
			err = SaveBias(Bias{PlayerID: "1", SPR: 1, Reason: "fuzz"})
		} else {
			err = DeleteBias("1")
		}
		after, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		switch {
		case !readable && err == nil:
			t.Fatalf("saved over an unreadable file %q: now %q", file, after)
		case !readable && !bytes.Equal(after, file):
			t.Fatalf("an unreadable file %q changed to %q", file, after)
		case readable && err != nil && !errors.Is(err, ErrNoBias):
			t.Fatalf("a readable file %q: %v", file, err)
		case err == nil:
			var now []Bias
			if json.Unmarshal(after, &now) != nil {
				t.Fatalf("saved %q, not a bias list", after)
			}
			has := false
			for _, b := range now {
				has = has || b.PlayerID == "1"
			}
			if has != save {
				t.Fatalf("after saving (%v) player 1's bias over %q: %q", save, file, after)
			}
		}
	})
}
