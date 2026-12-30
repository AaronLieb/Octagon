package characters

import (
	"strings"
	"unicode"

	"github.com/agnivade/levenshtein"
)

// shown are the names Ultimate shows for its fighters on the VS screen, with
// their start.gg IDs. Some costumes have names of their own: the Koopalings
// are Bowser Jr., Alex, Zombie and Enderman are Steve, Alph is Olimar, and
// Hero's are named for each Dragon Quest hero. ROY is both Bowser Jr.'s
// costume and Fire Emblem's fighter: it's taken to be Fire Emblem's, as
// players at The Octagon don't play the Koopaling. Mii fighters show the
// Mii's own name, four digits at The Octagon (IsMii), so they aren't here:
// FromScreen takes them to be Mii Brawlers.
var shown = map[string]int{
	"MARIO": 1302, "DONKEY KONG": 1280, "LINK": 1296, "SAMUS": 1328, "DARK SAMUS": 1408,
	"YOSHI": 1338, "KIRBY": 1295, "FOX": 1286, "PIKACHU": 1319, "LUIGI": 1301, "NESS": 1313,
	"CAPTAIN FALCON": 1274, "JIGGLYPUFF": 1293, "PEACH": 1317, "DAISY": 1277, "BOWSER": 1273,
	"ICE CLIMBERS": 1290, "SHEIK": 1329, "ZELDA": 1340, "DR. MARIO": 1282, "PICHU": 1318,
	"FALCO": 1285, "MARTH": 1304, "LUCINA": 1300, "YOUNG LINK": 1339, "GANONDORF": 1287,
	"MEWTWO": 1310, "CHROM": 1409, "MR. GAME & WATCH": 1405, "META KNIGHT": 1307,
	"PIT": 1320, "DARK PIT": 1278, "ZERO SUIT SAMUS": 1341, "WARIO": 1335, "SNAKE": 1331,
	"IKE": 1291, "POKÉMON TRAINER": 1321, "DIDDY KONG": 1279, "LUCAS": 1299, "SONIC": 1332,
	"KING DEDEDE": 1294, "OLIMAR": 1314, "ALPH": 1314, "LUCARIO": 1298, "R.O.B.": 1323,
	"TOON LINK": 1333, "WOLF": 1337, "VILLAGER": 1334, "MEGA MAN": 1305,
	"WII FIT TRAINER": 1336, "ROSALINA & LUMA": 1325, "LITTLE MAC": 1297, "GRENINJA": 1289,
	"PALUTENA": 1316, "PAC-MAN": 1315, "ROBIN": 1324, "SHULK": 1330, "ROY": 1326,
	"BOWSER JR.": 1272, "LARRY": 1272, "WENDY": 1272, "IGGY": 1272, "MORTON": 1272,
	"LEMMY": 1272, "LUDWIG": 1272,
	"DUCK HUNT": 1283, "RYU": 1327, "KEN": 1410, "CLOUD": 1275, "CORRIN": 1276,
	"BAYONETTA": 1271, "INKLING": 1292, "RIDLEY": 1322, "SIMON": 1411, "RICHTER": 1412,
	"KING K. ROOL": 1407, "ISABELLE": 1413, "INCINEROAR": 1406, "PIRANHA PLANT": 1441,
	"JOKER": 1453, "HERO": 1526, "LUMINARY": 1526, "ERDRICK": 1526, "SOLO": 1526, "EIGHT": 1526,
	"BANJO & KAZOOIE": 1530, "TERRY": 1532, "BYLETH": 1539, "MIN MIN": 1747,
	"STEVE": 1766, "ALEX": 1766, "ZOMBIE": 1766, "ENDERMAN": 1766,
	"SEPHIROTH": 1777, "PYRA": 1795, "MYTHRA": 1795, "KAZUYA": 1846, "SORA": 1897,
}

// byLetters is shown by each name's letters (lettersOf), so that a read
// with stray spaces or dots is still an exact match.
var byLetters = func() map[string]int {
	m := make(map[string]int, len(shown))
	for name, id := range shown {
		m[lettersOf(name)] = id
	}
	return m
}()

// miiBrawler is Mii Brawler's start.gg ID.
const miiBrawler = 1311

// IsMii reports whether a name read off the VS screen is a Mii fighter's:
// at The Octagon they are named for their special moves, four digits from 1
// to 4, like 1332. Which kind of Mii it is isn't in the name.
func IsMii(text string) bool {
	t := strings.TrimSpace(text)
	if len(t) != 4 {
		return false
	}
	for _, r := range t {
		if r < '1' || r > '4' {
			return false
		}
	}
	return true
}

// Shown lists the names Ultimate shows for its fighters on the VS screen.
func Shown() []string {
	out := make([]string, 0, len(shown))
	for name := range shown {
		out = append(out, name)
	}
	return out
}

// lettersOf is a name's letters and digits, upper case, without accents.
func lettersOf(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r == 'É' {
			r = 'E'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FromScreen returns the start.gg ID of the fighter whose name Ultimate shows
// as text, read off the screen. A misread letter is allowed in a name of 5
// letters or more, as long as no other name is as close, and the text isn't
// a word of a longer name: FALCON is half of CAPTAIN FALCON, not Falco.
//
// A Mii's name (IsMii) doesn't say which kind it is: it's taken to be a Mii
// Brawler, the one played at The Octagon.
func FromScreen(text string) (int, bool) {
	if IsMii(text) {
		return miiBrawler, true
	}
	read := lettersOf(text)
	if read == "" {
		return 0, false
	}
	if id, ok := byLetters[read]; ok {
		return id, true
	}
	for name := range shown {
		for _, w := range strings.Fields(name) {
			if lettersOf(w) == read && lettersOf(name) != read {
				return 0, false
			}
		}
	}
	best, second, id := 99, 99, 0
	for name, n := range shown {
		d := levenshtein.ComputeDistance(read, lettersOf(name))
		switch {
		case d < best:
			best, second, id = d, best, n
		case d < second && n != id:
			second = d
		}
	}
	allowed := 0
	if len(read) >= 5 {
		allowed = 1
	}
	if best > allowed || second <= best {
		return 0, false
	}
	return id, true
}
