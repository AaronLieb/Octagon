package watcher

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

type fakeScenes struct {
	shown []string
	err   error
}

func (f *fakeScenes) show(name string) error {
	if f.err != nil {
		return f.err
	}
	f.shown = append(f.shown, name)
	return nil
}

func (f *fakeScenes) ShowCamera() error { return f.show("camera") }
func (f *fakeScenes) ShowGame() error   { return f.show("game") }

func (f *fakeScenes) expect(t *testing.T, when string, want ...string) {
	t.Helper()
	if !slices.Equal(f.shown, want) {
		t.Fatalf("%s: shown %v, want %v", when, f.shown, want)
	}
}

func newSceneSession(api Octagon) (*Session, *fakeScenes) {
	s, scenes := NewSession(api, nil, 5), &fakeScenes{}
	s.UseScenes(scenes)
	return s, scenes
}

// won plays a game and returns when the watcher called it.
func won(s *Session, at time.Time, side int) time.Time { return game(s, at, side).Add(-time.Minute) }

func start(s *Session, at time.Time) {
	s.Handle(context.Background(), []Event{{Kind: GameStarted, At: at, Stocks: 3}})
}

func TestSessionShowsTheCameraBetweenGames(t *testing.T) {
	s, scenes := newSceneSession(newFake())
	ctx := context.Background()
	end := won(s, t0, 0)
	hudGone := end.Add(-goneAfter)
	s.Tick(ctx, hudGone.Add(5*time.Second-time.Millisecond))
	scenes.expect(t, "just under 5 s after the HUD went", "game")
	s.Tick(ctx, hudGone.Add(5*time.Second))
	s.Tick(ctx, hudGone.Add(6*time.Second))
	scenes.expect(t, "5 s after the HUD went", "game", "camera")
	start(s, end.Add(time.Minute))
	scenes.expect(t, "as the next game starts", "game", "camera", "game")
}

func TestSessionKeepsTheGameOnceTheNextStarts(t *testing.T) {
	s, scenes := newSceneSession(newFake())
	end := won(s, t0, 0)
	start(s, end.Add(time.Second))
	s.Tick(context.Background(), end.Add(time.Minute))
	scenes.expect(t, "after a game started within the wait", "game", "game")
}

func TestSessionKeepsTheGameAtASetsEnd(t *testing.T) {
	for _, tc := range []struct {
		name    string
		saveErr error
	}{{"reported", nil}, {"not saved yet", errors.New("busy")}, {"reported by a TO", ErrReported}} {
		t.Run(tc.name, func(t *testing.T) {
			api := newFake()
			api.set.BestOf = 3
			s, scenes := newSceneSession(api)
			end := won(s, t0, 0)
			api.saveErr = tc.saveErr
			end = won(s, end.Add(time.Second), 0)
			s.Tick(context.Background(), end.Add(time.Minute))
			scenes.expect(t, "after the set", "game", "game")
		})
	}
}

func TestSessionKeepsTheGameWhenATOEndsTheSetInTheWait(t *testing.T) {
	api := newFake()
	api.set.BestOf = 5
	s, scenes := newSceneSession(api)
	end := won(s, t0, 0)
	end = won(s, end.Add(time.Second), 0)
	api.bestOf = 3
	s.Tick(context.Background(), end)
	s.Tick(context.Background(), end.Add(time.Minute))
	scenes.expect(t, "after a TO said it's a best of 3", "game", "game")
}

func TestSessionKeepsTheGameAfterAnUnclearEnd(t *testing.T) {
	s, scenes := newSceneSession(newFake())
	at := unsure(s, t0)
	s.Tick(context.Background(), at)
	scenes.expect(t, "after an unclear end", "game")
	// Its winner isn't known, so the next game could be the set's last.
	end := won(s, at, 0)
	s.Tick(context.Background(), end.Add(time.Minute))
	scenes.expect(t, "after a game that follows one", "game", "game")
}

func TestSessionSwitchesOnceReplaysEnd(t *testing.T) {
	s, scenes := newSceneSession(newFake())
	s.replay.Lock()
	start(s, t0)
	s.Tick(context.Background(), t0.Add(time.Second))
	scenes.expect(t, "while a replay plays")
	s.replay.Unlock()
	s.Tick(context.Background(), t0.Add(2*time.Second))
	scenes.expect(t, "once it ends", "game")
}

func TestSessionRetriesASwitch(t *testing.T) {
	s, scenes := newSceneSession(newFake())
	scenes.err = errors.New("OBS is busy")
	start(s, t0)
	scenes.err = nil
	s.Tick(context.Background(), t0.Add(sceneRetry-time.Millisecond))
	scenes.expect(t, "before the retry")
	s.Tick(context.Background(), t0.Add(sceneRetry))
	scenes.expect(t, "at the retry", "game")
}
