package startgg

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// Regression: the report page's query asked for 100 sets a page, which start.gg
// refuses once a bracket has that many (it counted 1002 objects on Octagon
// #100, where the limit is 1000). Each limit here was measured on #100.
func TestSetPageSizes(t *testing.T) {
	src, err := os.ReadFile("genqlient.graphql")
	if err != nil {
		t.Fatal(err)
	}
	limits := map[string]int{
		"GetReportableSets": 60, // 602 objects a page of 50, with pools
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
}
