package characters

import "testing"

func TestFromScreen(t *testing.T) {
	tests := []struct {
		read string
		want int // 0 for none
	}{
		{"PALUTENA", 1316},
		{"CAPTAIN FALCON", 1274},
		{"CAPTAINFALCON", 1274},
		{"FALCO", 1285},
		{"POKÉMON TRAINER", 1321},
		{"POKEMON TRAINER", 1321},
		{"R.O.B.", 1323},
		{"ROB", 1323},
		{"PAC-MAN", 1315},
		{"LARRY", 1272},
		{"LUDWIG", 1272},
		{"BOWSER JR.", 1272},
		{"ALEX", 1766},
		{"ZOMBIE", 1766},
		{"ENDERMAN", 1766},
		{"ALPH", 1314},
		{"PYRA", 1795},
		{"MYTHRA", 1795},
		{"ROSALINA & LUMA", 1325},
		{"GRENlNJA", 1289},  // a misread letter
		{"PALUTENAA", 1316}, // one too many
		{"ROY", 1326},       // Bowser Jr.'s costume too, but taken to be Fire Emblem's Roy
		{"1332", 1311},      // a Mii, taken to be a Brawler
		{"F0X", 0},          // too short to allow a misread
		{"BOB", 0},          // a Mii
		{"", 0},             // nothing read
		{"7:00", 0},         // the clock
		{"FALCON", 0},       // between Falco and Captain Falcon: neither
	}
	for _, tt := range tests {
		got, ok := FromScreen(tt.read)
		if got != tt.want || ok != (tt.want != 0) {
			t.Errorf("FromScreen(%q) = %d, %v; want %d", tt.read, got, ok, tt.want)
		}
	}
}

// Every fighter Ultimate names has a start.gg character, and every start.gg
// character other than the Miis and Random has a name on the VS screen.
func TestShownCoversCharacters(t *testing.T) {
	ids := map[int]bool{}
	for _, name := range Shown() {
		id := shown[name]
		if _, ok := Name(id); !ok {
			t.Errorf("%s: no start.gg character %d", name, id)
		}
		ids[id] = true
		if got, ok := FromScreen(name); !ok || got != id {
			t.Errorf("FromScreen(%q) = %d, %v; want %d", name, got, ok, id)
		}
	}
	for _, c := range Characters {
		switch c.Name {
		case "Mii Brawler", "Mii Swordfighter", "Mii Gunner", "Random":
			continue
		}
		if !ids[c.ID] {
			t.Errorf("%s has no name on the VS screen", c.Name)
		}
	}
}

func TestIsMii(t *testing.T) {
	for text, want := range map[string]bool{"1332": true, "3212": true, " 1111 ": true, "1352": false, "133": false, "13321": false, "MARIO": false, "": false} {
		if got := IsMii(text); got != want {
			t.Errorf("IsMii(%q) = %v, want %v", text, got, want)
		}
	}
}
