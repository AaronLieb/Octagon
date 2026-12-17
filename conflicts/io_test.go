package conflicts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/config"
)

// useTempConfig points the config directory at an empty temporary one, so tests
// never touch the real conflicts file.
func useTempConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(config.GetConfigPath(), 0o755); err != nil {
		t.Fatal(err)
	}
}

func conflictWith(reason string, expiresIn time.Duration) Conflict {
	c := Conflict{
		Priority: 1,
		Reason:   reason,
		Players:  []Player{{Name: "A", ID: 1}, {Name: "B", ID: 2}},
	}
	if expiresIn != 0 {
		exp := time.Now().Add(expiresIn)
		c.Expiration = &exp
	}
	return c
}

func reasons(conflicts []Conflict) string {
	var rs []string
	for _, c := range conflicts {
		rs = append(rs, c.Reason)
	}
	return strings.Join(rs, ",")
}

func mustRead(t *testing.T, file string) []Conflict {
	t.Helper()
	conflicts, err := readConflictsFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return conflicts
}

func mustWrite(t *testing.T, file string, conflicts ...Conflict) {
	t.Helper()
	if err := writeConflictsFile(file, conflicts); err != nil {
		t.Fatal(err)
	}
}

func TestGetConflictsMissingFile(t *testing.T) {
	useTempConfig(t)
	if got := GetConflicts(nil); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestGetConflictsRemovesExpiredFromMainFile(t *testing.T) {
	useTempConfig(t)
	mustWrite(t, ConflictFile, conflictWith("forever", 0), conflictWith("old", -time.Hour), conflictWith("later", time.Hour))

	if got := reasons(GetConflicts(nil)); got != "forever,later" {
		t.Errorf("active = %s", got)
	}
	if got := reasons(mustRead(t, ConflictFile)); got != "forever,later" {
		t.Errorf("file = %s", got)
	}
}

// Regression: an expired conflict anywhere used to cause the extra files'
// conflicts to be written permanently into the main file.
func TestGetConflictsDoesNotMergeExtraFiles(t *testing.T) {
	useTempConfig(t)
	mustWrite(t, ConflictFile, conflictWith("main", 0), conflictWith("old", -time.Hour))
	mustWrite(t, "extra.json", conflictWith("extra", 0), conflictWith("extra old", -time.Hour))

	if got := reasons(GetConflicts([]string{"extra.json"})); got != "main,extra" {
		t.Errorf("active = %s", got)
	}
	if got := reasons(mustRead(t, ConflictFile)); got != "main" {
		t.Errorf("main file = %s, want only its own conflicts", got)
	}
	if got := reasons(mustRead(t, "extra.json")); got != "extra,extra old" {
		t.Errorf("extra file was modified: %s", got)
	}
}

func TestSaveConflictAppends(t *testing.T) {
	useTempConfig(t)
	for _, r := range []string{"first", "second"} {
		if err := SaveConflict(conflictWith(r, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if got := reasons(mustRead(t, ConflictFile)); got != "first,second" {
		t.Errorf("file = %s", got)
	}
}

// Regression: a typo in the file used to make the next save erase everything.
func TestInvalidFileIsNeverOverwritten(t *testing.T) {
	useTempConfig(t)
	path := filepath.Join(config.GetConfigPath(), ConflictFile)
	const broken = `[{"reason": "hand-edited",}]`
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SaveConflict(conflictWith("new", 0)); err == nil {
		t.Error("SaveConflict: expected an error")
	}
	if err := DeleteConflict("any"); err == nil {
		t.Error("DeleteConflict: expected an error")
	}
	GetConflicts(nil)

	if got, _ := os.ReadFile(path); string(got) != broken {
		t.Errorf("file was overwritten with %s", got)
	}
}

func TestDeleteConflict(t *testing.T) {
	useTempConfig(t)
	later := conflictWith("b", time.Hour)
	later.Round = &brackets.Round{Losers: true, Number: 2}
	mustWrite(t, ConflictFile, conflictWith("a", 0), conflictWith("expired", -time.Hour), later, conflictWith("c", 0))
	key := GetConflicts(nil)[1].Key()

	// Regression: deleting by position removed the wrong conflict if the list
	// had changed since the page was loaded.
	if err := DeleteConflict(GetConflicts(nil)[0].Key()); err != nil {
		t.Fatal(err)
	}
	if err := DeleteConflict(key); err != nil {
		t.Fatal(err)
	}
	if got := reasons(mustRead(t, ConflictFile)); got != "c" {
		t.Errorf("file = %s, want c", got)
	}
	for _, k := range []string{key, "", "0"} {
		if err := DeleteConflict(k); !errors.Is(err, ErrNotFound) {
			t.Errorf("DeleteConflict(%q) = %v, want ErrNotFound", k, err)
		}
	}
}

func TestDeleteConflictRemovesOneDuplicate(t *testing.T) {
	useTempConfig(t)
	mustWrite(t, ConflictFile, conflictWith("same", 0), conflictWith("same", 0))
	if err := DeleteConflict(GetConflicts(nil)[0].Key()); err != nil {
		t.Fatal(err)
	}
	if got := reasons(mustRead(t, ConflictFile)); got != "same" {
		t.Errorf("file = %s, want one left", got)
	}
}
