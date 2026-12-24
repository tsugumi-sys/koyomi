package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionAndHelp(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	var out strings.Builder
	if err := run([]string{"--version"}, nil, &out); err != nil || out.String() != "kym "+version+"\n" {
		t.Fatalf("version = %q, %v", out.String(), err)
	}
	for _, args := range [][]string{{"--help"}, {"auth", "--help"}} {
		out.Reset()
		if err := run(args, nil, &out); err != nil {
			t.Fatal(err)
		}
		for _, command := range []string{"--version", "auth google", "auth list", "auth remove <email>"} {
			if !strings.Contains(out.String(), command) {
				t.Errorf("help for %v missing %q", args, command)
			}
		}
	}
}

func TestAuthCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("KOYOMI_GOOGLE_CREDENTIALS", "")
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "koyomi", "google.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	const login = `{"sub":"alice-id","email":"alice@example.com","client_id":"client","client_secret":"secret","token":{"refresh_token":"refresh"}}`
	if err := os.WriteFile(path, []byte(login), 0600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, args := range [][]string{
		{"auth"}, {"auth", "unknown"}, {"auth", "google", "extra"}, {"auth", "list", "extra"},
		{"auth", "remove"}, {"auth", "remove", ""}, {"auth", "remove", "alice@example.com", "extra"},
		{"auth", "remove", "nobody@example.com"}, {"--version", "extra"},
	} {
		if err := run(args, nil, &out); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"auth", "list"}, "Google Calendar  alice@example.com"},
		{[]string{"auth", "remove", "alice@example.com"}, "Removed the local Google sign-in"},
		{[]string{"auth", "list"}, "No saved Google accounts"},
	} {
		out.Reset()
		if err := run(test.args, nil, &out); err != nil || !strings.Contains(out.String(), test.want) {
			t.Fatalf("%v = %q, %v", test.args, out.String(), err)
		}
	}
}
