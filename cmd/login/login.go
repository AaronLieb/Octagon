// Package login logs Octagon in to start.gg's website, which it needs to change
// registrations.
package login

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	startggprod "github.com/AaronLieb/octagon/startgg/prod"
	"github.com/charmbracelet/log"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"
)

//go:embed window.swift
var windowSource []byte

func Command() *cli.Command {
	return &cli.Command{
		Name:  "login",
		Usage: "Log in to start.gg, to add players to events",
		Description: `Opens a window with start.gg's login page. Once you have logged in, the
login is saved here, and also sent to the website if --server is given.`,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "server",
				Aliases: []string{"s"},
				Usage:   "Also log in the website at this address, e.g. https://octagon.beer",
			},
		},
		Action: run,
	}
}

func run(ctx context.Context, cmd *cli.Command) error {
	server := strings.TrimSuffix(cmd.String("server"), "/")
	if server != "" && !strings.HasPrefix(server, "http") {
		return fmt.Errorf("--server must start with https://, like https://octagon.beer")
	}

	session, err := loginWithWindow(ctx)
	if err != nil {
		return err
	}
	if session, err = startggprod.SaveSession(ctx, session); err != nil {
		return err
	}
	log.Infof("Logged in to start.gg as %s", session.User)

	if server != "" {
		return upload(ctx, server, session)
	}
	return nil
}

// loginWithWindow shows the login window until start.gg accepts its cookies.
func loginWithWindow(ctx context.Context) (startggprod.Session, error) {
	program, err := buildWindow(ctx)
	if err != nil {
		return startggprod.Session{}, err
	}
	return watchWindow(ctx, program, startggprod.Verify)
}

// watchWindow runs the login window program and checks each set of cookies it
// prints with verify. It closes the window once some work.
func watchWindow(ctx context.Context, program string, verify func(context.Context, startggprod.Session) (string, error)) (startggprod.Session, error) {
	ctx, cancel := context.WithCancel(ctx)
	window := exec.CommandContext(ctx, program)
	out, err := window.StdoutPipe()
	if err != nil {
		cancel()
		return startggprod.Session{}, err
	}
	window.Stderr = os.Stderr
	if err := window.Start(); err != nil {
		cancel()
		return startggprod.Session{}, fmt.Errorf("failed to open the login window: %w", err)
	}
	// Regression: waiting before cancelling left the window open after logging in.
	defer func() {
		cancel()
		_ = window.Wait()
	}()
	log.Info("Log in to start.gg in the window that opened")

	lines := bufio.NewScanner(out)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var session startggprod.Session
		if err := json.Unmarshal(lines.Bytes(), &session); err != nil {
			continue
		}
		// Cookies change several times while logging in. These may not be the last.
		if _, err := verify(ctx, session); err == nil {
			return session, nil
		} else if !errors.Is(err, startggprod.ErrNotLoggedIn) {
			log.Debug("checking cookies", "err", err)
		}
	}
	return startggprod.Session{}, errors.New("the login window was closed before logging in")
}

// buildWindow compiles the login window, or reuses an earlier build of the same
// source, and returns the path of the program.
func buildWindow(ctx context.Context) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("octagon login needs a Mac. Log in on one with --server to log in the website")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(windowSource)
	dir := filepath.Join(cache, "octagon")
	program := filepath.Join(dir, "login-window-"+hex.EncodeToString(sum[:6]))
	if _, err := os.Stat(program); err == nil {
		return program, nil
	}

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	source := filepath.Join(dir, "login-window.swift")
	if err := os.WriteFile(source, windowSource, 0o600); err != nil {
		return "", err
	}
	log.Info("Building the login window (only needed once)...")
	build := exec.CommandContext(ctx, "xcrun", "swiftc", //nolint:gosec // program and source are paths this function made in the user's cache
		"-swift-version", "5", "-O", "-o", program, source)
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("failed to build the login window, check that Xcode's command line tools are installed (xcode-select --install): %w\n%s", err, out)
	}
	return program, nil
}

// upload sends the session to the website, which is behind a password.
func upload(ctx context.Context, server string, session startggprod.Session) error {
	fmt.Printf("Username for %s: ", server)
	user, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	fmt.Printf("Password for %s: ", server)
	password, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}

	body, err := json.Marshal(map[string]string{"cookie": session.Cookie, "userAgent": session.UserAgent})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, server+"/api/startgg/session", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(strings.TrimSpace(user), string(password))

	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("failed to reach %s: %w", server, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%s didn't accept that username and password", server)
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1000))
		return fmt.Errorf("%s couldn't save the login (%s): %s", server, resp.Status, msg)
	}
	log.Infof("Logged in %s too", server)
	return nil
}
