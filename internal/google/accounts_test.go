package google

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"
)

func TestGoogleIDToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const issuer = "https://accounts.google.com"
	keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}
	verify := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: "desktop"})
	for _, test := range []struct {
		name, issuer, client, sub, email string
		expiry                           time.Duration
	}{
		{"valid", issuer, "desktop", "123", "me@example.com", time.Hour},
		{"wrong issuer", "another", "desktop", "123", "me@example.com", time.Hour},
		{"wrong client", issuer, "other", "123", "me@example.com", time.Hour},
		{"expired", issuer, "desktop", "123", "me@example.com", -time.Hour},
		{"no email", issuer, "desktop", "123", "", time.Hour},
		{"no subject", issuer, "desktop", "", "me@example.com", time.Hour},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims, err := json.Marshal(map[string]any{
				"iss": test.issuer, "aud": test.client, "sub": test.sub, "email": test.email,
				"exp": time.Now().Add(test.expiry).Unix(),
			})
			if err != nil {
				t.Fatal(err)
			}
			signed, err := signer.Sign(claims)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := signed.CompactSerialize()
			if err != nil {
				t.Fatal(err)
			}
			token := (&oauth2.Token{}).WithExtra(map[string]any{"id_token": raw})
			got, err := tokenIdentity(t.Context(), token, verify)
			if test.name == "valid" {
				if err != nil || got.Subject != test.sub || got.Email != test.email {
					t.Fatalf("identity %v, %v", got, err)
				}
			} else if err == nil {
				t.Error("accepted invalid ID token")
			}
		})
	}
	if _, err := tokenIdentity(t.Context(), &oauth2.Token{}, verify); err == nil {
		t.Error("accepted missing ID token")
	}
}

func temporaryLoginPath(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := sessionPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func testLogin(client, id, email string) session {
	return session{
		credentials: credentials{ID: client, Secret: client + "-secret"},
		identity:    identity{Subject: id, Email: email},
		Token:       &oauth2.Token{AccessToken: "access-" + id, RefreshToken: "refresh-" + id},
	}
}

func TestAccountSessions(t *testing.T) {
	for _, secondClient := range []string{"client1", "client2"} {
		t.Run(secondClient, func(t *testing.T) {
			path := temporaryLoginPath(t)
			first := testLogin("client1", "alice", "alice@example.com")
			second := testLogin(secondClient, "bob", "bob@example.com")
			renew := testLogin("client3", "alice", "new-address@example.com")
			if secondClient == first.ID {
				renew.credentials = first.credentials
			}
			renew.Token.AccessToken = "renewed"
			for _, login := range []session{first, second, renew} {
				if err := saveLogin(path, login, strings.NewReader(""), io.Discard); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("KOYOMI_GOOGLE_CREDENTIALS", "")
			accounts, err := Open(t.Context())
			if err != nil || len(accounts) != 2 {
				t.Fatalf("opened %d accounts: %v", len(accounts), err)
			}
			want := map[string]session{renew.Email: renew, second.Email: second}
			for _, account := range accounts {
				login, ok := want[account.Name]
				if !ok || account.Err != nil {
					t.Fatalf("unexpected account %q, %v", account.Name, account.Err)
				}
				delete(want, account.Name)
				file := accountPath(path, login.Subject)
				info, err := os.Stat(file)
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("session permissions %v, %v", info, err)
				}
				got, err := readSession(file)
				if err != nil || got.credentials != login.credentials || got.identity != login.identity {
					t.Fatalf("wrong saved identity or client: %v", err)
				}
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "Bearer "+login.Token.AccessToken {
						t.Error("wrong account token")
					}
					fmt.Fprint(w, `{"items":[]}`)
				}))
				defer server.Close()
				provider := account.Provider.(*Calendar)
				provider.endpoint = server.URL
				if _, err := provider.Week(t.Context(), time.Now()); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestRefreshPreservesNewSignIn(t *testing.T) {
	path := temporaryLoginPath(t)
	old := testLogin("old", "alice", "alice@example.com")
	current := testLogin("new", "alice", "alice@example.com")
	if err := saveSession(path, current); err != nil {
		t.Fatal(err)
	}
	source := refreshSource{oauth2.StaticTokenSource(old.Token), old, path}
	if _, err := source.Token(); err == nil {
		t.Fatal("expected the previous client to request a restart")
	}
	saved, err := readSession(path)
	if err != nil || saved.credentials != current.credentials {
		t.Fatal("stale refresh replaced the new OAuth client")
	}
}

func TestLegacyLogin(t *testing.T) {
	path := temporaryLoginPath(t)
	original := testLogin("shared", "", "")
	if err := saveSession(path, original); err != nil {
		t.Fatal(err)
	}
	second := testLogin("shared", "bob", "bob@example.com")
	if err := saveLogin(path, second, strings.NewReader("\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	old, err := readSession(path)
	if err != nil || old.Subject != "" || old.Token.RefreshToken != original.Token.RefreshToken {
		t.Fatal("default answer replaced old login")
	}
	accounts, err := Open(t.Context())
	if err != nil || len(accounts) != 2 || accounts[0].Name != "Previous account" {
		t.Fatalf("missing legacy account: %v", err)
	}
	var prompt strings.Builder
	if err := saveLogin(path, second, strings.NewReader("yes\n"), &prompt); err != nil || prompt.Len() != 0 {
		t.Fatalf("reconnecting a known account asked about legacy login: %v", err)
	}
	first := testLogin("shared", "alice", "alice@example.com")
	if err := saveLogin(path, first, strings.NewReader("y\n"), &prompt); err != nil || !strings.Contains(prompt.String(), first.Email) {
		t.Fatalf("expected a prompt to identify the original sign-in: %v", err)
	}
	if err := saveLogin(path, first, strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
	accounts, err = Open(t.Context())
	if err != nil || len(accounts) != 2 || accounts[0].Name != first.Email || accounts[1].Name != second.Email {
		t.Fatalf("re-authenticating legacy account duplicated or replaced a login: %v", err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "google", "bad.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	accounts, err = Open(t.Context())
	if err != nil || len(accounts) != 3 || accounts[0].Provider == nil || accounts[1].Err == nil && accounts[2].Err == nil {
		t.Fatalf("bad session should only affect one account: %v", err)
	}
}

func TestListAndRemoveAccounts(t *testing.T) {
	legacy := temporaryLoginPath(t)
	t.Setenv("KOYOMI_GOOGLE_CREDENTIALS", "")
	alice := testLogin("shared", "alice-id", "alice@example.com")
	bob := testLogin("shared", "bob-id", "bob@example.com")
	// An upgraded login retains its original path but now has an email.
	if err := saveSession(legacy, alice); err != nil {
		t.Fatal(err)
	}
	if err := saveLogin(legacy, bob, strings.NewReader(""), io.Discard); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	const want = "Google Calendar  alice@example.com\nGoogle Calendar  bob@example.com\n"
	if err := ListAccounts(&out); err != nil || out.String() != want {
		t.Fatalf("expected a provider and email per account, got %q, %v", out.String(), err)
	}
	for _, selector := range []string{"", "bob", "bob-id", "../google.json", "other@example.com"} {
		if err := RemoveAccount(selector); err == nil {
			t.Errorf("accepted %q", selector)
		}
	}
	if err := RemoveAccount("BOB@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(accountPath(legacy, bob.Subject)); !os.IsNotExist(err) {
		t.Fatalf("removed login still on disk: %v", err)
	}
	if err := RemoveAccount(bob.Email); err == nil {
		t.Fatal("removed a missing account")
	}
	accounts, err := Open(t.Context())
	if err != nil || len(accounts) != 1 || accounts[0].Name != alice.Email {
		t.Fatalf("expected only the original account: %v", err)
	}
	if err := RemoveAccount(alice.Email); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("upgraded login still on disk: %v", err)
	}
}

func TestRemovalRejectsAmbiguousAndInvalidSessions(t *testing.T) {
	legacy := temporaryLoginPath(t)
	first := testLogin("shared", "first", "same@example.com")
	second := testLogin("shared", "second", "SAME@example.com")
	wrong := testLogin("shared", "wrong", "wrong@example.com")
	files := map[string]session{
		accountPath(legacy, first.Subject):            first,
		accountPath(legacy, second.Subject):           second,
		accountPath(legacy, "mismatch"):               wrong,
		accountPath(legacy, "disabled") + ".disabled": testLogin("other", "disabled", "disabled@example.com"),
	}
	for path, login := range files {
		if err := saveSession(path, login); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(legacy, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, selector := range []string{first.Email, wrong.Email, "disabled@example.com"} {
		if err := RemoveAccount(selector); err == nil {
			t.Errorf("unexpectedly removed %q", selector)
		}
	}
	var out strings.Builder
	if err := ListAccounts(&out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, first.Email) || !strings.Contains(got, second.Email) ||
		strings.Count(got, "Unreadable") != 2 || strings.Contains(got, wrong.Email) || strings.Contains(got, "disabled") {
		t.Errorf("unexpected listing %q", got)
	}
	for path := range files {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
}
