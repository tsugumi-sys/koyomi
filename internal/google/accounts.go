package google

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
	"golang.org/x/oauth2"
)

func googleVerifier(ctx context.Context, clientID string) *oidc.IDTokenVerifier {
	keys := oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs")
	return oidc.NewVerifier("https://accounts.google.com", keys, &oidc.Config{ClientID: clientID})
}

func (i identity) valid() bool {
	return i.Subject != "" && strings.Contains(i.Email, "@") && strings.IndexFunc(i.Email, unicode.IsControl) < 0
}

func tokenIdentity(ctx context.Context, token *oauth2.Token, verifier *oidc.IDTokenVerifier) (identity, error) {
	raw, _ := token.Extra("id_token").(string)
	if raw == "" {
		return identity{}, errors.New("Google did not return an ID token. Run 'kym auth google' again.")
	}
	id, err := verifier.Verify(ctx, raw)
	if err != nil {
		return identity{}, fmt.Errorf("Could not verify the Google ID token: %w", err)
	}
	var user identity
	if err := id.Claims(&user); err != nil || !user.valid() {
		return identity{}, errors.New("Missing or invalid Google account ID or email address.")
	}
	return user, nil
}

// Google subjects are opaque. Keep both them and email addresses out of paths.
func accountPath(legacy, subject string) string {
	return filepath.Join(filepath.Dir(legacy), "google", fmt.Sprintf("%x.json", sha256.Sum256([]byte(subject))))
}

func readSession(path string) (session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return session{}, err
	}
	var s session
	if json.Unmarshal(data, &s) != nil || s.Token == nil || s.Token.RefreshToken == "" || s.ID == "" || s.Secret == "" {
		return session{}, fmt.Errorf("Invalid session %s. Run 'kym auth google' again.", filepath.Base(path))
	}
	return s, nil
}

func saveLogin(legacy string, s session, in io.Reader, out io.Writer) error {
	path := accountPath(legacy, s.Subject)
	// The old single-account file did not record an identity. Never infer
	// ownership from the OAuth client, which may serve multiple users.
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		if old, err := readSession(legacy); err == nil {
			switch old.Subject {
			case s.Subject:
				path = legacy
			case "":
				fmt.Fprintf(out, "Is %s the same account as your previous koyomi login? [y/N] ", s.Email)
				answer, _ := bufio.NewReader(in).ReadString('\n')
				switch strings.ToLower(strings.TrimSpace(answer)) {
				case "y", "yes":
					path = legacy
				}
			}
		}
	}
	return saveSession(path, s)
}

type savedLogin struct {
	path    string
	session session
	err     error
}

func (login savedLogin) name() string {
	if login.err == nil && login.session.Email == "" {
		return "Previous account"
	}
	return login.session.Email
}

// Discover the same local sessions for the CLI and the calendar without
// opening an OAuth client or refreshing any tokens.
func savedLogins() ([]savedLogin, error) {
	legacy, err := sessionPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(filepath.Dir(legacy), "google")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	paths := []string{legacy}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".json") {
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
	}
	var logins []savedLogin
	for _, path := range paths {
		s, err := readSession(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		anonymous := path == legacy && s.identity == (identity{})
		if err == nil && !anonymous && (!s.identity.valid() || path != legacy && path != accountPath(legacy, s.Subject)) {
			err = fmt.Errorf("Invalid Google account file %q.", filepath.Base(path))
			s = session{}
		}
		logins = append(logins, savedLogin{path, s, err})
	}
	return logins, nil
}

func ListAccounts(out io.Writer) error {
	logins, err := savedLogins()
	if err != nil {
		return err
	}
	if len(logins) == 0 {
		fmt.Fprintln(out, "No saved Google accounts. Run 'kym auth google' to sign in.")
	}
	for _, login := range logins {
		name := login.name()
		if login.err != nil {
			name = fmt.Sprintf("Unreadable session %q", filepath.Base(login.path))
		}
		fmt.Fprintf(out, "Google Calendar  %s\n", name)
	}
	return nil
}

// RemoveAccount deletes a local sign-in only when one saved email matches.
func RemoveAccount(email string) error {
	if !strings.Contains(email, "@") {
		return errors.New("Run 'kym auth remove <email>' with a saved email address.")
	}
	logins, err := savedLogins()
	if err != nil {
		return err
	}
	var target string
	for _, login := range logins {
		if login.err != nil || !strings.EqualFold(login.session.Email, email) {
			continue
		}
		if target != "" {
			return errors.New("Multiple Google accounts match that email. No sign-in was removed.")
		}
		target = login.path
	}
	if target == "" {
		return errors.New("No matching Google account. Run 'kym auth list' to see saved accounts.")
	}
	return os.Remove(target)
}

// Open loads the original login and each independently refreshable session.
// A bad file should not prevent other calendars from opening.
func Open(ctx context.Context) ([]calendar.Account, error) {
	logins, err := savedLogins()
	if err != nil {
		return nil, err
	}
	var accounts []calendar.Account
	var failures []error
	for _, login := range logins {
		a := calendar.Account{ID: filepath.Base(login.path), Name: login.name(), Err: login.err}
		if a.Err != nil {
			failures = append(failures, a.Err)
		} else {
			a.Provider = login.session.calendar(ctx, login.path)
		}
		accounts = append(accounts, a)
	}
	if len(accounts) == 0 {
		return nil, errors.New("Run 'kym auth google' to sign in first.")
	}
	if len(failures) == len(accounts) {
		return nil, errors.Join(failures...)
	}
	return accounts, nil
}
