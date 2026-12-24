package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func fixture() calendar.Event {
	start := time.Date(2026, 1, 5, 6, 30, 0, 0, time.FixedZone("JST", 9*3600))
	return calendar.Event{ID: "a", ETag: "v1", Start: start, End: start.Add(time.Hour), Title: "朝会: 🗓", Description: "本文\n---\n\n次の行"}
}

func TestMarkdown(t *testing.T) {
	base := fixture()
	base.Account = "work"
	for _, allDay := range []bool{false, true} {
		for _, days := range []int{0, 2} {
			e := base
			if allDay {
				e.AllDay = true
				e.Start = calendar.Midnight(e.Start)
				e.End = e.Start.AddDate(0, 0, 1)
			}
			e.End = e.End.AddDate(0, 0, days)
			got, err := parse(format(e), e)
			if err != nil || got != e {
				t.Errorf("round trip: %+v %v, want %+v", got, err, e)
			}
		}
	}
}

func TestNewEventAtEndOfDay(t *testing.T) {
	cursor := calendar.CursorAt(time.Date(2026, 12, 31, 23, 15, 0, 0, time.FixedZone("JST", 9*3600)))
	draft, ok := cursor.NewEvent()
	if !ok {
		t.Fatal("no draft for the last hour")
	}
	text := format(draft)
	if !strings.Contains(text, "date: 2026/12/31\nend_date: 2027/01/01\nfrom: 23:00\nto: 00:00\ntitle: ") {
		t.Fatalf("unexpected draft: %q", text)
	}
	text = strings.Replace(text, "title: ", "title: Countdown", 1)
	got, err := parse(text, draft)
	draft.Title = "Countdown"
	if err != nil || got != draft {
		t.Fatalf("edited draft: %+v, %v", got, err)
	}
}

func TestClockFormatsAndRounding(t *testing.T) {
	base := fixture()
	for _, tc := range []struct{ input, want string }{
		{"6:37am", "05 06:30"}, {"6:38 AM", "05 06:45"}, {"5:50pm", "05 17:45"},
		{"12:00pm", "05 12:00"}, {"12:00am", "05 00:00"}, {"23:53", "06 00:00"}, {"9:08", "05 09:15"},
	} {
		got, err := parseClock(calendar.Midnight(base.Start), tc.input)
		if err != nil || got.Format("02 15:04") != tc.want {
			t.Errorf("%s: %v, %v", tc.input, got, err)
		}
	}
	text := "---\ndate: 01/05/2026\nfrom: 6:30am\nto: 5:50pm\ntitle: A: B\n---\n説明"
	e, err := parse(text, base)
	if err != nil || !e.Start.Equal(base.Start) || e.End.Format("15:04") != "17:45" || e.Title != "A: B" || e.Description != "説明" || e.ID != base.ID || e.ETag != base.ETag {
		t.Fatalf("parse: %+v %v", e, err)
	}
}

func TestInvalidMetadata(t *testing.T) {
	base := fixture()
	for _, pair := range [][2]string{
		{"2026/01/05", "2026/02/29"}, {"from:", "start:"}, {"06:30", "25:00"}, {"06:30", "12:5"},
		{"07:30", "06:31"}, {"07:30", "05:00"}, {"title:", "title: x\ntitle:"}, {"title: 朝会: 🗓", "title:"},
	} {
		text := strings.Replace(format(base), pair[0], pair[1], 1)
		_, err := parse(text, base)
		if err == nil {
			t.Errorf("accepted: %q", text)
			continue
		}
		retry := annotate(annotate(text, err), err)
		if strings.Count(retry, errorPrefix) != 1 || !strings.Contains(retry, err.Error()+"\n---\n"+base.Description) {
			t.Errorf("bad diagnostic: %q", retry)
		}
	}
}

func TestEditorReopensAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "test editor")
	err := os.WriteFile(script, []byte(`#!/bin/sh
set -eu
test "$1" = --wait
echo "$2" >> "$VISITS"
if grep -q '^# koyomi: from:' "$2"; then
  sed 's/from: bad/from: 6:39am/' "$2" > "$2.new"
else
  sed 's/from: 06:30/from: bad/' "$2" > "$2.new"
fi
mv "$2.new" "$2"
`), 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISITS", filepath.Join(dir, "visits"))
	t.Setenv("VISUAL", "'"+script+"' --wait")
	s := Session{Original: fixture()}
	if err := s.Run(); err != nil {
		t.Fatal(err)
	}
	if !s.Saved || s.Result == nil || s.Result.Start.Format("15:04") != "06:45" {
		t.Fatalf("result: %+v", s.Result)
	}
	data, err := os.ReadFile(os.Getenv("VISITS"))
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(paths) != 2 || paths[0] != paths[1] {
		t.Fatalf("editor invocations: %q", paths)
	}
	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Fatalf("temporary file left behind")
	}
	t.Setenv("VISUAL", "true")
	cancelled := Session{Original: fixture()}
	if err := cancelled.Run(); err != nil || cancelled.Result != nil || cancelled.Saved {
		t.Errorf("unchanged: %+v %v", cancelled.Result, err)
	}
}

func TestSaveWithoutChanges(t *testing.T) {
	script := filepath.Join(t.TempDir(), "save")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nset -eu\ncp \"$1\" \"$1.new\"\nmv \"$1.new\" \"$1\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "'"+script+"'")
	session := Session{Original: fixture()}
	if err := session.Run(); err != nil || !session.Saved || session.Result != nil {
		t.Fatalf("same content should count as a save without an update: %+v %v", session, err)
	}
}

func TestTextEditPreservesExistingTime(t *testing.T) {
	e := fixture()
	e.Start = e.Start.Add(4 * time.Minute)
	e.End = e.Start.Add(2 * time.Minute)
	got, err := parse(strings.Replace(format(e), "朝会", "相談", 1), e)
	if err != nil || !got.Start.Equal(e.Start) || !got.End.Equal(e.End) {
		t.Fatalf("text edit changed the time: %+v, %v", got, err)
	}
}
