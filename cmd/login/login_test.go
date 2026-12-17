package login

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	startggprod "github.com/AaronLieb/octagon/startgg/prod"
)

// fakeWindow writes a program that reports two sets of cookies, then stays open
// like the real window until it is stopped.
func fakeWindow(t *testing.T) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "window")
	script := "#!/bin/sh\n" +
		"echo '{\"cookie\":\"a=1\"}'\n" +
		"echo 'not json'\n" +
		"echo '{\"cookie\":\"a=1; gg_session=2\",\"userAgent\":\"Safari\"}'\n" +
		"exec sleep 60\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return program
}

func verify(_ context.Context, s startggprod.Session) (string, error) {
	if s.Cookie == "a=1; gg_session=2" {
		return "alieb", nil
	}
	return "", startggprod.ErrNotLoggedIn
}

func TestWatchWindowClosesItOnceLoggedIn(t *testing.T) {
	done := make(chan struct{})
	var session startggprod.Session
	var err error
	go func() {
		session, err = watchWindow(context.Background(), fakeWindow(t), verify)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the window was left open after logging in")
	}
	if err != nil || session.Cookie != "a=1; gg_session=2" || session.UserAgent != "Safari" {
		t.Errorf("got %+v, %v", session, err)
	}
}

func TestWatchWindowClosedBeforeLogin(t *testing.T) {
	program := filepath.Join(t.TempDir(), "window")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho '{\"cookie\":\"a=1\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := watchWindow(context.Background(), program, verify); err == nil {
		t.Error("no error when the window closed before logging in")
	}
}
