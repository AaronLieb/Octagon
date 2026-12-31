package startgg

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// start.gg refuses a request over 1000 objects. Each size was measured on Octagon #100, the biggest.
func TestSetPageSizes(t *testing.T) {
	src, err := os.ReadFile("genqlient.graphql")
	if err != nil {
		t.Fatal(err)
	}
	limits := map[string]int{
		"GetReportableSets": 60, // 782 objects, with pools and scores
		"GetResultSets":     50,
		"GetSets":           100, // 901
	}
	for name, limit := range limits {
		m := regexp.MustCompile(`(?s)query ` + name + `\(.*?sets\(page: \$page, perPage: (\d+)`).FindSubmatch(src)
		if m == nil {
			t.Errorf("%s: no paged sets", name)
			continue
		}
		if n, _ := strconv.Atoi(string(m[1])); n > limit {
			t.Errorf("%s asks for %d sets a page; start.gg refuses more than %d on a big bracket", name, n, limit)
		}
	}
	// 25 of Octagon #100's sets with their 89 games were 874 objects, about 7 a game and 10 a set.
	if setsWithGamesPerPage > 20 {
		t.Errorf("AllSetsWithGames asks for %d sets a page; start.gg refuses more than 20 that all go to game 5", setsWithGamesPerPage)
	}
}
