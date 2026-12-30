package players

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AaronLieb/octagon/config"
)

// A player list that can't be read, hand-edited or of the wrong shape, is
// never saved over: entering players fails, and the file is left to fix.
func TestRecordKeepsAnUnreadableFile(t *testing.T) {
	for _, broken := range []string{`{oops`, `[]`, `{"1": 5}`, `{"1": {"id": 1}}`, `"players"`, `{} {}`, ``} {
		t.Run(broken, func(t *testing.T) {
			isolate(t)
			path := filepath.Join(config.GetConfigPath(), File)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Record(200, []Entry{{ID: "1", Tag: "Alice"}}); err == nil {
				t.Error("Record succeeded")
			}
			if data, _ := os.ReadFile(path); string(data) != broken {
				t.Errorf("file is now %q", data)
			}
		})
	}
}
