// Package tui implements the single-week Bubble Tea interface.
package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
	"github.com/tsugumi-sys/koyomi/internal/editor"
)

type screen int

const (
	weekView screen = iota
	searchView
	detailView
)

type Model struct {
	ctx              context.Context
	provider         calendar.Provider
	width, height    int
	now, sunday      time.Time
	events           []calendar.Event
	days             [7]day
	cursor           calendar.Cursor
	top              int
	selected         string
	screen           screen
	query            string
	result, scroll   int
	leader, deleting bool
	loading, busy    bool
	generation       int
	cancel           context.CancelFunc
	problem, notice  string
}

type pollMsg time.Time
type fetchedMsg struct {
	generation int
	events     []calendar.Event
	err        error
}
type editedMsg struct {
	event *calendar.Event
	saved bool
	err   error
}
type changedMsg struct {
	event   calendar.Event
	deleted bool
	err     error
}

func New(ctx context.Context, provider calendar.Provider, now time.Time) *Model {
	m := &Model{ctx: ctx, provider: provider, now: now, width: 80, height: 24}
	m.goTo(now)
	return m
}

func (m *Model) goTo(t time.Time) {
	m.sunday = calendar.Sunday(t)
	m.cursor = calendar.CursorAt(t)
	m.events, m.days, m.selected = nil, [7]day{}, ""
	m.top = (t.Hour() - 1) * slotsPerHour
	m.adjustWeek()
	m.problem, m.notice = "", ""
}

func poll() tea.Cmd {
	return tea.Tick(10*time.Second, func(t time.Time) tea.Msg { return pollMsg(t) })
}

func (m *Model) Init() tea.Cmd { return tea.Batch(m.fetch(), poll()) }

func (m *Model) stopFetch() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.generation++
	m.loading = false
}

func (m *Model) fetch() tea.Cmd {
	m.stopFetch()
	m.loading = true
	ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
	m.cancel = cancel
	generation, sunday, provider := m.generation, m.sunday, m.provider
	return func() tea.Msg {
		defer cancel()
		events, err := provider.Week(ctx, sunday)
		return fetchedMsg{generation, events, err}
	}
}

func (m *Model) candidates() []eventCard {
	d := m.days[m.cursor.Day.Weekday()]
	return append(d.timedAt(m.cursor), d.allDay...)
}

func (m *Model) current() (eventCard, bool) {
	for _, card := range m.candidates() {
		if card.ID == m.selected {
			return card, true
		}
	}
	return eventCard{}, false
}

func (m *Model) focusFirst() {
	m.selected = ""
	if cards := m.candidates(); len(cards) > 0 {
		m.selected = cards[0].ID
	}
}

// Only Tab wraps. Vertical movement continues into the adjacent hour
// once it reaches the end of the timed events.
func (m *Model) stepFocus(step int, wrap bool) bool {
	d := m.days[m.cursor.Day.Weekday()]
	cards := d.timedAt(m.cursor)
	if wrap {
		cards = append(cards, d.allDay...)
	}
	for i, card := range cards {
		if card.ID == m.selected {
			next := i + step
			if wrap {
				next = (next + len(cards)) % len(cards)
			} else if next < 0 || next >= len(cards) {
				return false
			}
			m.selected = cards[next].ID
			return true
		}
	}
	return false
}

// Only explicit navigation to an event (search or edit) can reposition the
// cursor to its start. Preserve the hour if the event already overlaps it.
func (m *Model) locate(e calendar.Event) {
	span, ok := e.BlocksOn(m.cursor.Day)
	if !ok || !m.cursor.Blocks().Overlaps(span) {
		target := calendar.CursorAt(e.Start)
		if e.Start.Before(m.sunday) && e.End.After(m.sunday) {
			target = calendar.CursorAt(m.sunday)
		}
		if e.AllDay {
			target.Hour = m.cursor.Hour
		}
		if !calendar.Sunday(target.Day).Equal(m.sunday) {
			m.goTo(target.Day)
		}
		m.cursor = target
		m.adjustWeek()
	}
	m.selected = e.ID
}

func (m *Model) setEvents(events []calendar.Event) {
	previous, hadSelection := m.current()
	m.events, m.days = events, layout(m.sunday, events)
	b, found := m.current()
	if !found {
		if m.screen == detailView {
			m.screen, m.deleting = weekView, false
			m.notice = "Event moved or deleted."
		}
		m.focusFirst()
		b, found = m.current()
	}
	if hadSelection != found || previous.Event != b.Event {
		m.deleting = false
	}
	m.adjustWeek()
	if m.screen == searchView {
		m.result = min(m.result, max(0, len(m.matches())-1))
	}
}

// Editor and write commands operate on a snapshot. A late poll cannot
// replace the selection or its ETag while a change is in progress.
func (m *Model) edit(event calendar.Event) tea.Cmd {
	m.stopFetch()
	m.busy = true
	// Restore the week when the editor releases the terminal, including
	// while the provider is still saving the change.
	m.screen = weekView
	session := &editor.Session{Original: event}
	return tea.Exec(session, func(err error) tea.Msg {
		return editedMsg{event: session.Result, saved: session.Saved, err: err}
	})
}

func (m *Model) change(event calendar.Event, deleted bool) tea.Cmd {
	m.stopFetch()
	m.busy = true
	ctx, provider := m.ctx, m.provider
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		var err error
		if deleted {
			err = provider.Delete(ctx, event)
		} else {
			err = provider.Update(ctx, event)
		}
		return changedMsg{event, deleted, err}
	}
}

func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := message.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.adjustWeek()
	case tea.MouseWheelMsg:
		if m.screen == weekView && !m.busy {
			switch msg.Button {
			case tea.MouseWheelUp:
				m.scrollWeek(-1)
			case tea.MouseWheelDown:
				m.scrollWeek(1)
			}
		}
	case pollMsg:
		m.now = time.Time(msg).In(m.sunday.Location())
		if !m.busy && !m.loading {
			return m, tea.Batch(m.fetch(), poll())
		}
		return m, poll()
	case fetchedMsg:
		if msg.generation != m.generation {
			break
		}
		m.loading = false
		if msg.err != nil {
			m.problem = msg.err.Error()
			break
		}
		m.problem = ""
		m.setEvents(msg.events)
	case editedMsg:
		m.busy = false
		if msg.err != nil || (!msg.saved && msg.event == nil) {
			m.screen = detailView
			if msg.err != nil {
				m.notice = msg.err.Error()
			}
		} else if msg.event != nil {
			return m, m.change(*msg.event, false)
		}
	case changedMsg:
		m.busy = false
		if msg.err != nil {
			m.screen = detailView
			m.notice = msg.err.Error()
			break
		}
		m.screen = weekView
		if msg.deleted {
			m.setEvents(slices.DeleteFunc(m.events, func(e calendar.Event) bool { return e.ID == msg.event.ID }))
			m.notice = "Event deleted."
		} else {
			// Keep the rest of the week visible while the write is confirmed.
			m.locate(msg.event)
			m.notice = "Event saved."
			events := slices.DeleteFunc(m.events, func(e calendar.Event) bool { return e.ID == msg.event.ID })
			m.setEvents(append(events, msg.event))
		}
		return m, m.fetch()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if !m.busy {
			m.notice = ""
			return m, m.key(msg)
		}
	case tea.PasteMsg:
		if m.screen == searchView {
			m.query += singleLine(msg.Content)
			m.result = 0
		}
	}
	return m, nil
}
