package characters

import (
	"fmt"
	"os"
	"testing"
)

func TestGetCharacterIDRandom(t *testing.T) {
	const randomID = 1746 // start.gg's "Random Character"

	for _, input := range []string{"Random", "random", " RANDOM ", "Random Character", "randm"} {
		t.Run(input, func(t *testing.T) {
			got, ok := GetCharacterID(input)
			if !ok || got != randomID {
				t.Errorf("GetCharacterID(%q) = %d, %v; want %d, true", input, got, ok, randomID)
			}
		})
	}
}

// Every name and alias must resolve to its own character, so that adding an
// entry can't shadow an existing one.
func TestGetCharacterIDNamesAndAliases(t *testing.T) {
	for _, char := range Characters {
		for _, term := range append([]string{char.Name}, char.Aliases...) {
			got, ok := GetCharacterID(term)
			if !ok || got != char.ID {
				t.Errorf("GetCharacterID(%q) = %d, %v; want %d (%s)", term, got, ok, char.ID, char.Name)
			}
		}
	}
}

func TestGetCharacterIDEmpty(t *testing.T) {
	if got, ok := GetCharacterID("  "); ok {
		t.Errorf("GetCharacterID(blank) = %d, true; want false", got)
	}
}

// The web reporter shows a stock icon for every character.
func TestEveryCharacterHasAnIcon(t *testing.T) {
	for _, char := range Characters {
		if _, err := os.Stat(fmt.Sprintf("../web/public/characters/%d.webp", char.ID)); err != nil {
			t.Errorf("no icon for %s: %v", char.Name, err)
		}
	}
}
