// Package google connects the primary Google Calendar to koyomi.
package google

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/oauth2"
)

type credentials struct {
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
}

type session struct {
	credentials
	Token *oauth2.Token `json:"token"`
}

func (c credentials) config() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     c.ID,
		ClientSecret: c.Secret,
		Endpoint: oauth2.Endpoint{
			AuthURL:   "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL:  "https://oauth2.googleapis.com/token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
		Scopes: []string{"https://www.googleapis.com/auth/calendar.events.owned"},
	}
}

func readCredentials() (credentials, error) {
	path := os.Getenv("KOYOMI_GOOGLE_CREDENTIALS")
	if path == "" {
		return credentials{}, errors.New("Set KOYOMI_GOOGLE_CREDENTIALS to the path of your Google desktop OAuth client JSON file.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return credentials{}, err
	}
	var file struct{ Installed credentials }
	if err := json.Unmarshal(data, &file); err != nil {
		return credentials{}, fmt.Errorf("Invalid OAuth client JSON: %w", err)
	}
	if file.Installed.ID == "" || file.Installed.Secret == "" {
		return credentials{}, errors.New("Use the JSON file for a Google OAuth client of type Desktop app.")
	}
	return file.Installed, nil
}

func sessionPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "koyomi", "google.json"), nil
}

func saveSession(path string, s session) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Keep the old login intact if writing a refreshed token fails.
	file, err := os.CreateTemp(dir, ".google-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := json.NewEncoder(file).Encode(s); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func Authenticate(ctx context.Context, out io.Writer) error {
	c, err := readCredentials()
	if err != nil {
		return err
	}
	path, err := sessionPath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	token, err := authorize(ctx, c.config(), out, openBrowser)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Sign-in timed out. Run 'koyomi auth google' to try again.")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("Google sign-in canceled.")
	}
	if err != nil {
		return err
	}
	if token.RefreshToken == "" {
		return errors.New("Google did not return a refresh token. Run 'koyomi auth google' again.")
	}
	return saveSession(path, session{credentials: c, Token: token})
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
	default:
		return exec.Command("xdg-open", url).Run()
	}
}

func authorize(ctx context.Context, cfg *oauth2.Config, out io.Writer, open func(string) error) (*oauth2.Token, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	state, verifier := rand.Text(), oauth2.GenerateVerifier()
	cfg.RedirectURL = "http://" + listener.Addr().String() + "/"
	code := make(chan string, 1)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/" || r.URL.Query().Get("state") != state {
			http.Error(w, "Invalid OAuth callback", http.StatusBadRequest)
			return
		}
		value := r.URL.Query().Get("code")
		if value == "" {
			http.Error(w, "Access denied. Return to koyomi.", http.StatusForbidden)
		} else {
			fmt.Fprintln(w, "Return to koyomi. You can close this tab.")
		}
		select {
		case code <- value:
		default:
		}
	})
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	defer server.Close()
	authURL := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "consent"))
	fmt.Fprintln(out, "🔐 Opening Google sign-in in your browser. Grant access within 5 minutes.")
	// Some launchers wait for the browser to close. Accept the callback immediately.
	opened := make(chan error, 1)
	go func() { opened <- open(authURL) }()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case err := <-failed:
			return nil, err
		case err := <-opened:
			if err != nil {
				fmt.Fprintf(out, "🔗 Could not launch the browser. Open this link on the same device.\n\n%s\n\n", authURL)
			}
		case value := <-code:
			if value == "" {
				return nil, errors.New("Google sign-in canceled.")
			}
			return cfg.Exchange(ctx, value, oauth2.VerifierOption(verifier))
		}
	}
}

// ReuseTokenSource serializes refreshes, including the write to disk.
type refreshSource struct {
	source      oauth2.TokenSource
	credentials credentials
	path        string
}

func (s refreshSource) Token() (*oauth2.Token, error) {
	token, err := s.source.Token()
	if err != nil {
		return nil, fmt.Errorf("Run 'koyomi auth google' again. Token refresh failed: %w", err)
	}
	if err := saveSession(s.path, session{s.credentials, token}); err != nil {
		return nil, err
	}
	return token, nil
}

func Open(ctx context.Context) (*Calendar, error) {
	path, err := sessionPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var s session
	if json.Unmarshal(data, &s) != nil || s.Token == nil || s.Token.RefreshToken == "" || s.ID == "" || s.Secret == "" {
		return nil, errors.New("Run 'koyomi auth google' to sign in first.")
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: 15 * time.Second})
	source := refreshSource{s.config().TokenSource(ctx, s.Token), s.credentials, path}
	client := oauth2.NewClient(ctx, oauth2.ReuseTokenSource(s.Token, source))
	return &Calendar{client: client, endpoint: "https://www.googleapis.com/calendar/v3/calendars/primary/events"}, nil
}
