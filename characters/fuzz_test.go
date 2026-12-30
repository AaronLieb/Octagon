package characters

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// screenSeeds are reads like the HUD reader's: names, misreads, Miis, the
// clock, and junk.
var screenSeeds = []string{
	"PALUTENA", "CAPTAIN FALCON", "CAPTAINFALCON", "FALCON", "FALCO", "POKÉMON TRAINER",
	"R.O.B.", "ROB", "ROY", "1332", "4444", "1235", "0000", " 1332 ", "F0X", "7:00", "",
	"GRENlNJA", "PALUTENAA", "MR. GAME & WATCH", "BOWSER JR.", "LINK", "YOUNG LINK",
	"DARK", "KING", "\x00", "ÉÉÉÉ", "mario", "  ",
}

// FuzzFromScreen checks FromScreen never panics, always answers the same for
// the same read (it walks maps, whose order changes every time), and answers
// only with a start.gg character.
func FuzzFromScreen(f *testing.F) {
	for _, s := range screenSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, read string) {
		id, ok := FromScreen(read)
		if ok != (id != 0) {
			t.Fatalf("FromScreen(%q) = %d, %v: an ID without ok, or ok without one", read, id, ok)
		}
		if ok {
			if _, known := Name(id); !known {
				t.Fatalf("FromScreen(%q) = %d, not a start.gg character", read, id)
			}
		}
		for range 5 {
			if again, ok2 := FromScreen(read); again != id || ok2 != ok {
				t.Fatalf("FromScreen(%q) = %d, %v, then %d, %v", read, id, ok, again, ok2)
			}
		}
	})
}

// FuzzIsMii checks IsMii against its definition: four digits from 1 to 4,
// spaces around them ignored. Every Mii is a Mii Brawler to FromScreen.
func FuzzIsMii(f *testing.F) {
	for _, s := range screenSeeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, read string) {
		trimmed := strings.TrimSpace(read)
		want := len(trimmed) == 4 && strings.Trim(trimmed, "1234") == ""
		if got := IsMii(read); got != want {
			t.Fatalf("IsMii(%q) = %v, want %v", read, got, want)
		}
		if want {
			if id, ok := FromScreen(read); !ok || id != miiBrawler {
				t.Fatalf("FromScreen(Mii %q) = %d, %v, want Mii Brawler", read, id, ok)
			}
		}
	})
}

// Every name Ultimate shows reads as its fighter however its case, spacing
// and punctuation come out: FromScreen compares letters alone.
func TestFromScreenIgnoresCaseAndSpacing(t *testing.T) {
	variants := map[string]func(string) string{
		"lower case":     strings.ToLower,
		"title case":     func(s string) string { return strings.ToUpper(s[:1]) + strings.ToLower(s[1:]) },
		"padded":         func(s string) string { return "  " + s + " " },
		"without spaces": func(s string) string { return strings.ReplaceAll(s, " ", "") },
		"without dots":   func(s string) string { return strings.ReplaceAll(s, ".", "") },
		"tab-separated":  func(s string) string { return strings.ReplaceAll(s, " ", "\t") },
	}
	for _, name := range Shown() {
		want := shown[name]
		for how, change := range variants {
			read := change(name)
			if !utf8.ValidString(read) {
				continue // title-casing a name that starts with an accent
			}
			if got, ok := FromScreen(read); !ok || got != want {
				t.Errorf("FromScreen(%q) (%s %s) = %d, %v; want %d", read, how, name, got, ok, want)
			}
		}
	}
}

// FuzzGetCharacterID checks a TO's typed name always finds the same
// character, whatever order the names are tried in.
func FuzzGetCharacterID(f *testing.F) {
	for _, s := range []string{"mario", "falco", "fal", "xx", "", "!!!", "pyra mythra", "zz", "gw", "roy"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		id, ok := GetCharacterID(name)
		if ok {
			if _, known := Name(id); !known {
				t.Fatalf("GetCharacterID(%q) = %d, not a character", name, id)
			}
		}
		for range 5 {
			if again, ok2 := GetCharacterID(name); again != id || ok2 != ok {
				t.Fatalf("GetCharacterID(%q) = %d, then %d: it depends on map order", name, id, again)
			}
		}
	})
}

// No two fighters' names have the same letters, or one would read as the other.
func TestShownLettersAreUnique(t *testing.T) {
	seen := map[string]string{}
	for _, name := range Shown() {
		l := lettersOf(name)
		if other, ok := seen[l]; ok && shown[other] != shown[name] {
			t.Errorf("%s and %s are both %s", other, name, l)
		}
		seen[l] = name
	}
}
