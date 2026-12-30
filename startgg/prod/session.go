package startggprod

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/AaronLieb/octagon/config"
)

const sessionFile = "startgg-session.json"

// Session is a TO's login on start.gg's website. The cookie gives full access to their account:
// never log or return it, and only write it to a file only they can read.
type Session struct {
	Cookie    string    `json:"cookie"`
	UserAgent string    `json:"userAgent"` // of the browser that logged in
	User      string    `json:"user"`      // gamer tag
	SavedAt   time.Time `json:"savedAt"`
}

// LoadSession returns the saved session, or ErrNotLoggedIn.
func LoadSession() (Session, error) {
	var s Session
	err := config.ReadJSON(sessionFile, &s)
	if err == nil && s.Cookie == "" {
		err = ErrNotLoggedIn
	}
	return s, err
}

// Verify returns the gamer tag of a session's user.
func Verify(ctx context.Context, s Session) (string, error) {
	return currentUser(withClient(ctx, NewClient(URL, s)))
}

func currentUser(ctx context.Context) (string, error) {
	resp, err := GetCurrentUser(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to check the start.gg login: %w", err)
	}
	if resp.CurrentUser.Id == 0 {
		return "", ErrNotLoggedIn
	}
	return resp.CurrentUser.Player.GamerTag, nil
}

// SaveSession verifies a session, then saves it for every later request.
func SaveSession(ctx context.Context, s Session) (Session, error) {
	user, err := Verify(ctx, s)
	if err != nil {
		return Session{}, err
	}
	s.User = user
	s.SavedAt = time.Now()
	if err := config.WriteJSONPrivate(sessionFile, s); err != nil {
		return Session{}, err
	}
	forget()
	return s, nil
}

// DeleteSession forgets the saved session.
func DeleteSession() error {
	err := os.Remove(config.GetConfigPath() + sessionFile)
	forget()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
