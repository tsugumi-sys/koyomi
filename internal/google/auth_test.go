package google

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestAuthorizeLoopback(t *testing.T) {
	t.Run("automatic", func(t *testing.T) { testAuthorize(t, true) })
	t.Run("manual fallback", func(t *testing.T) { testAuthorize(t, false) })
}

func testAuthorize(t *testing.T, automatic bool) {
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "example" || r.FormValue("code_verifier") == "" || r.FormValue("client_id") != "test-client" {
			t.Errorf("wrong token request: %v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"test-access","refresh_token":"test-refresh","token_type":"Bearer"}`)
	}))
	defer tokenServer.Close()
	config := credentials{ID: "test-client", Secret: "test-secret"}.config()
	config.Endpoint.TokenURL = tokenServer.URL
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	reader, writer := io.Pipe()
	defer reader.Close()
	launched := make(chan string, 1)
	open := func(link string) error {
		launched <- link
		if !automatic {
			return errors.New("no browser")
		}
		// Simulate a launcher that keeps running while the user signs in.
		<-ctx.Done()
		return nil
	}
	type outcome struct {
		token *oauth2.Token
		err   error
	}
	result := make(chan outcome, 1)
	go func() {
		token, err := authorize(ctx, config, writer, open)
		writer.Close()
		result <- outcome{token, err}
	}()
	scanner := bufio.NewScanner(reader)
	if !scanner.Scan() || !strings.Contains(scanner.Text(), "🔐 Opening Google sign-in") {
		t.Fatal("missing browser instructions")
	}
	var target string
	select {
	case target = <-launched:
	case <-ctx.Done():
		t.Fatal("browser was not launched")
	}
	if !automatic {
		if !scanner.Scan() || !strings.Contains(scanner.Text(), "🔗 Could not launch the browser") {
			t.Fatal("missing fallback instructions")
		}
		for scanner.Scan() && scanner.Text() != target {
		}
		if scanner.Text() != target {
			t.Fatal("missing manual sign-in URL")
		}
	}
	link, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	if link.Scheme != "https" || link.Host != "accounts.google.com" {
		t.Fatalf("unexpected browser destination %v", link)
	}
	q := link.Query()
	if q.Get("state") == "" || q.Get("code_challenge_method") != "S256" || q.Get("access_type") != "offline" ||
		q.Get("prompt") != "select_account consent" || q.Get("scope") != "openid email https://www.googleapis.com/auth/calendar.events.owned" {
		t.Fatalf("auth query %v", q)
	}
	for _, state := range []string{"mismatch", q.Get("state")} {
		resp, err := http.Get(q.Get("redirect_uri") + "?code=example&state=" + state)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if (resp.StatusCode == http.StatusOK) != (state == q.Get("state")) {
			t.Errorf("callback status %d", resp.StatusCode)
		}
	}
	got := <-result
	if got.err != nil || got.token.RefreshToken != "test-refresh" {
		t.Fatalf("login: %+v", got)
	}
}

func TestCredentialsRequireFile(t *testing.T) {
	t.Setenv("KOYOMI_GOOGLE_CREDENTIALS", "")
	t.Setenv("GOOGLE_CLIENT_ID", "id")
	t.Setenv("GOOGLE_CLIENT_SECRET", "secret")
	if _, err := readCredentials(); err == nil || !strings.Contains(err.Error(), "KOYOMI_GOOGLE_CREDENTIALS") {
		t.Fatalf("expected credentials file instructions, got %v", err)
	}
}

func TestSessionStorage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := sessionPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context()); err == nil || !strings.Contains(err.Error(), "kym auth google") {
		t.Fatalf("expected sign-in instructions for missing token, got %v", err)
	}
	clientPath := filepath.Join(t.TempDir(), "google.json")
	if err := os.WriteFile(clientPath, []byte(`{"installed":{"client_id":"id","client_secret":"secret"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KOYOMI_GOOGLE_CREDENTIALS", clientPath)
	c, err := readCredentials()
	if err != nil || c.ID != "id" || c.Secret != "secret" {
		t.Fatalf("credentials: %v", err)
	}
	s := session{credentials: c, Token: &oauth2.Token{AccessToken: "token", RefreshToken: "refresh"}}
	if err := saveSession(path, s); err != nil {
		t.Fatal(err)
	}
	stat, err := os.Stat(path)
	if err != nil || stat.Mode().Perm() != 0600 {
		t.Fatalf("token permissions: %v %v", stat, err)
	}
	if _, err := Open(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshIsSaved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("refresh_token") != "old" {
			t.Error("missing refresh token")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"access","refresh_token":"new","expires_in":3600}`)
	}))
	defer server.Close()
	c := credentials{"id", "secret"}
	config := c.config()
	config.Endpoint.TokenURL = server.URL
	path := filepath.Join(t.TempDir(), "session.json")
	s := session{credentials: c, identity: identity{Subject: "123", Email: "me@example.com"}, Token: &oauth2.Token{RefreshToken: "old"}}
	if err := saveSession(path, s); err != nil {
		t.Fatal(err)
	}
	source := refreshSource{config.TokenSource(t.Context(), s.Token), s, path}
	if _, err := source.Token(); err != nil {
		t.Fatal(err)
	}
	saved, err := readSession(path)
	if err != nil || saved.Token.RefreshToken != "new" || saved.identity != s.identity {
		t.Fatalf("refresh not persisted: %v", err)
	}
}
