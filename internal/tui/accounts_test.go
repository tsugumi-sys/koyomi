package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func accountFixture(t *testing.T) (*Model, *testCalendar, *testCalendar) {
	t.Helper()
	now := time.Date(2026, 12, 23, 10, 15, 0, 0, time.UTC)
	e := calendar.Event{ID: "shared", Title: "Meeting", Start: now, End: now.Add(time.Hour), ETag: "home-version"}
	home := &testCalendar{events: []calendar.Event{e}}
	e.ETag = "work-version"
	work := &testCalendar{events: []calendar.Event{e}}
	m := NewWithAccounts(t.Context(), []calendar.Account{
		{ID: "a", Name: "me@home.example", Provider: home},
		{ID: "b", Name: "me@work.example", Provider: work},
	}, now)
	m.Update(m.fetch()())
	return m, home, work
}

func TestAccountsKeepIdenticalEventsSeparate(t *testing.T) {
	m, home, work := accountFixture(t)
	if len(m.events) != 2 || !strings.Contains(ansi.Strip(m.status()), "me@home.example") {
		t.Fatal("missing calendars or initial account label")
	}
	press(m, tea.KeyTab)
	m.Update(press(m, 'r')())
	if card, ok := m.current(); !ok || card.Account != "b" || card.ETag != "work-version" || !strings.Contains(ansi.Strip(m.status()), "me@work.example") {
		t.Fatal("lost the selected account on refresh")
	}
	press(m, ' ')
	press(m, 'f')
	m.Update(tea.PasteMsg{Content: "WORK.EXAMPLE meet"})
	if results := m.matches(); len(results) != 1 || results[0].Account != "b" {
		t.Fatalf("search returned %v", results)
	}
	press(m, tea.KeyEnter)
	card, ok := m.current()
	if !ok || card.Account != "b" || !strings.Contains(ansi.Strip(m.View().Content), "me@work.example") {
		t.Fatal("opened wrong account")
	}
	press(m, 'e')
	event := card.Event
	event.Title = "Work only"
	_, save := m.Update(editedMsg{kind: updateEvent, event: &event, saved: true})
	_, reload := m.Update(save())
	if len(m.events) != 2 || home.updated != "" || work.updated != "shared" || work.events[0].ETag != "work-version" {
		t.Fatal("edit affected another account")
	}
	m.Update(reload())
	press(m, tea.KeyEnter)
	press(m, 'd')
	_, reload = m.Update(press(m, 'd')())
	if len(m.events) != 1 || m.events[0].Account != "a" || work.deleted != "shared" || home.deleted != "" || home.events[0].Title != "Meeting" {
		t.Fatal("delete affected another account")
	}
	m.Update(reload())
	if card, ok := m.current(); !ok || card.Account != "a" {
		t.Fatal("remaining copy lost")
	}
}

func TestEditFromWeekUsesFocusedAccount(t *testing.T) {
	m, home, work := accountFixture(t)
	press(m, tea.KeyTab)
	if press(m, 'e') == nil || !m.busy || m.screen != weekView {
		t.Fatal("expected the editor without details or an account picker")
	}
	card, ok := m.current()
	if !ok || card.Account != "b" || card.ETag != "work-version" {
		t.Fatal("lost the selected copy of the meeting")
	}
	card.Title = "Work review"
	_, save := m.Update(editedMsg{kind: updateEvent, event: &card.Event, saved: true})
	_, reload := m.Update(save())
	m.Update(reload())
	if home.updated != "" || work.updated != card.ID || work.events[0] != card.Event {
		t.Fatal("update did not target only the selected account")
	}
	if m.busy || m.screen != weekView || m.selected != card.Key() {
		t.Fatal("save lost the selected meeting")
	}
}

func TestChooseAccountForNewEvent(t *testing.T) {
	m, home, work := accountFixture(t)
	press(m, 'i')
	if m.screen != accountView || m.busy {
		t.Fatal("expected account picker before editor")
	}
	press(m, tea.KeyEsc)
	if m.screen != weekView || m.busy {
		t.Fatal("picker did not cancel")
	}
	press(m, 'i')
	press(m, 'j')
	if !strings.Contains(ansi.Strip(m.View().Content), "me@work.example") || m.target != 1 {
		t.Fatal("missing target")
	}
	if press(m, tea.KeyEnter) == nil || !m.busy {
		t.Fatal("editor not opened")
	}
	draft, _ := m.cursor.NewEvent()
	draft.Account = m.accounts[m.target].ID
	draft.Title = "New"
	_, save := m.Update(editedMsg{kind: createEvent, event: &draft, saved: true})
	_, reload := m.Update(save())
	m.Update(reload())
	card, ok := m.current()
	if !ok || card.Account != "b" || card.Title != "New" || len(home.events) != 1 || len(work.events) != 2 {
		t.Fatal("create used wrong calendar")
	}
	draft.Account = "missing"
	if m.change(createEvent, draft) != nil || m.notice == "" {
		t.Fatal("unknown account must not fall back to another calendar")
	}
}

type offlineCalendar struct{ *testCalendar }

func (c offlineCalendar) Week(context.Context, time.Time) ([]calendar.Event, error) {
	return nil, errors.New("offline")
}

func TestPartialRefresh(t *testing.T) {
	m, home, work := accountFixture(t)
	m.accounts[1].Provider = offlineCalendar{work}
	home.events[0].Title = "Updated"
	m.Update(m.fetch()())
	if len(m.events) != 2 || m.events[0].Title != "Updated" || !strings.Contains(m.problem, "me@work.example") {
		t.Fatalf("expected partial refresh and named error, got %v %q", m.events, m.problem)
	}
	m.accounts[1].Provider = work
	m.Update(m.fetch()())
	if m.problem != "" {
		t.Fatal("error persisted after recovery")
	}
	m.accounts[1].Err = errors.New("invalid session")
	m.accounts[1].Provider = nil
	m.goTo(m.now)
	m.Update(m.fetch()())
	if len(m.events) != 1 || m.events[0].Account != "a" || !strings.Contains(m.problem, "invalid session") {
		t.Fatal("unavailable sign-in hid unrelated calendar")
	}
}

func TestAccountViewSizes(t *testing.T) {
	m, _, _ := accountFixture(t)
	for _, size := range [][2]int{{56, 12}, {80, 24}, {140, 36}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, screen := range []screen{weekView, searchView, detailView, accountView} {
			m.screen = screen
			content := m.View().Content
			lines := strings.Split(content, "\n")
			if len(lines) != size[1] {
				t.Fatalf("height %d, want %d", len(lines), size[1])
			}
			for _, line := range lines {
				if ansi.StringWidth(line) != size[0] {
					t.Fatalf("width %d row %q", size[0], ansi.Strip(line))
				}
			}
			if size[0] == 80 {
				t.Log("\n" + ansi.Strip(content))
			}
		}
	}
}
