package startgg_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// filteredOK are the queries allowed to filter sets. start.gg answers filtered
// queries from data up to half a minute old, so these must not decide what is
// ready to call or report.
var filteredOK = map[string]string{
	"GetByeSets":        "only the bracket's shape",
	"GetSetsForEntrant": "only the count",
}

var operation = regexp.MustCompile(`(?m)^(?:query|mutation) (\w+)`)

func TestQueriesDontFilterSets(t *testing.T) {
	for _, file := range []string{"genqlient.graphql", "prod/genqlient.graphql", "prod/admin.graphql"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		starts := operation.FindAllStringSubmatchIndex(src, -1)
		for i, m := range starts {
			end := len(src)
			if i+1 < len(starts) {
				end = starts[i+1][0]
			}
			name, body := src[m[2]:m[3]], src[m[0]:end]
			if strings.Contains(body, "filters:") {
				if _, ok := filteredOK[name]; !ok {
					t.Errorf("%s: %s filters its sets; fetch them all and filter in Go (tournament.FetchEventSets)", file, name)
				}
			}
		}
	}
}

// TestNoPublishBrackets: starting a bracket must never publish it.
func TestNoPublishBrackets(t *testing.T) {
	root := ".."
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".claude", ".git", "web", "tools", "media":
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasSuffix(path, ".graphql") && d.Name() != "schema.graphql":
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, line := range strings.Split(string(data), "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "publishBrackets") {
					t.Errorf("%s sends publishBrackets", path)
				}
			}
		case strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go"):
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "publishBrackets") {
					t.Errorf("%s sends publishBrackets", path)
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
