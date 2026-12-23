package editor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mattn/go-shellwords"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

// Session implements tea.ExecCommand, keeping the terminal while validation
// sends the user back to the editor.
type Session struct {
	Original    calendar.Event
	Saved       bool // The editor wrote a valid draft, even if the fields are unchanged.
	Result      *calendar.Event
	in          io.Reader
	out, stderr io.Writer
}

func (s *Session) SetStdin(r io.Reader)  { s.in = r }
func (s *Session) SetStdout(w io.Writer) { s.out = w }
func (s *Session) SetStderr(w io.Writer) { s.stderr = w }

func (s *Session) Run() error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "vi"
	}
	args, err := shellwords.Parse(editor)
	if err != nil || len(args) == 0 {
		return errors.New("Set VISUAL or EDITOR to a valid editor command.")
	}
	dir, err := os.MkdirTemp("", "koyomi-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "event.md")
	original := format(s.Original)
	draft := original
	for {
		if err := os.WriteFile(path, []byte(draft), 0600); err != nil {
			return err
		}
		before, err := os.Stat(path)
		if err != nil {
			return err
		}
		cmd := exec.Command(args[0], append(args[1:], path)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = s.in, s.out, s.stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("Editor failed: %w", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		if strings.TrimSpace(text) == "" {
			return nil
		}
		if text == draft {
			// A write without changes and quitting without saving produce the
			// same bytes. Editors may write in place or replace the file.
			after, err := os.Stat(path)
			if err != nil {
				return err
			}
			s.Saved = draft == original && (!os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()))
			return nil
		}
		event, err := parse(text, s.Original)
		if err != nil {
			draft = annotate(text, err)
			continue
		}
		s.Saved = true
		if event != s.Original {
			s.Result = &event
		}
		return nil
	}
}
