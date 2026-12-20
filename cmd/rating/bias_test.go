package rating

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/config"
)

func TestAddBias(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	db, err := cache.OpenInMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stdout := os.Stdout
	os.Stdout, _ = os.Open(os.DevNull)
	t.Cleanup(func() { os.Stdout = stdout })

	run := func(args ...string) error {
		cmd := biasCommand()
		cmd.Writer, cmd.ErrWriter = io.Discard, io.Discard
		return cmd.Run(context.Background(), append([]string{"bias", "add"}, args...))
	}
	for _, tt := range []struct {
		args []string
		want float64 // 0 for refused
	}{
		{[]string{"123", "1", "won", "a", "regional"}, 1},
		{[]string{"123", "+0.5", "close"}, 0.5},
		{[]string{"123", "--", "-1", "sandbagging"}, -1},
		{[]string{"123", "-1.5", "without --"}, -1.5},
		{[]string{"123", "0", "nothing"}, 0},
		{[]string{"123", "6", "too much"}, 0},
		{[]string{"123", "1.2x", "a multiplier"}, 0},
	} {
		_ = config.DeleteBias("123")
		err := run(tt.args...)
		b, ok := config.ActiveBias("123")
		if tt.want == 0 {
			if err == nil || ok {
				t.Errorf("%v: saved %+v, want it refused", tt.args, b)
			}
			continue
		}
		if err != nil || !ok || b.SPR != tt.want {
			t.Errorf("%v: err %v, saved %+v; want %v", tt.args, err, b, tt.want)
		}
	}
}
