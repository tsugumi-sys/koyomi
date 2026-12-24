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
	if err := id.Claims(&user); err != nil || user.Subject == "" || user.Email == "" || strings.IndexFunc(user.Email, unicode.IsControl) >= 0 {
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

// Open loads the original login and each independently refreshable session.
// A bad file should not prevent other calendars from opening.
func Open(ctx context.Context) ([]calendar.Account, error) {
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
	var accounts []calendar.Account
	var failures []error
	for _, path := range paths {
		s, err := readSession(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		a := calendar.Account{ID: filepath.Base(path), Name: s.Email, Err: err}
		if err == nil && path != legacy && (s.Subject == "" || s.Email == "" || path != accountPath(legacy, s.Subject)) {
			a.Err = fmt.Errorf("Invalid Google account file %s.", a.ID)
		}
		if a.Err != nil {
			failures = append(failures, a.Err)
		} else {
			if a.Name == "" {
				a.Name = "Previous account"
			}
			a.Provider = s.calendar(ctx, path)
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
