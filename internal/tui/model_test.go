package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

type testCalendar struct {
	events           []calendar.Event
	fetches          []time.Time
	updated, deleted string
}

func (c *testCalendar) Week(_ context.Context, sunday time.Time) ([]calendar.Event, error) {
	c.fetches = append(c.fetches, sunday)
	var result []calendar.Event
	for _, e := range c.events {
		if e.Overlaps(sunday, sunday.AddDate(0, 0, 7)) {
			result = append(result, e)
		}
	}
	return result, nil
}

func (c *testCalendar) Create(_ context.Context, event calendar.Event) (calendar.Event, error) {
	if event.ID != "" || event.ETag != "" {
		return calendar.Event{}, errors.New("new event inherited an existing ID or ETag")
	}
	event.ID, event.ETag = "created", "version1"
	c.events = append(c.events, event)
	return event, nil
}

func (c *testCalendar) Update(_ context.Context, event calendar.Event) error {
	c.updated = event.ID
	for i, e := range c.events {
		if e.ID == event.ID {
			c.events[i] = event
			return nil
		}
	}
	return errors.New("unknown event")
}

func (c *testCalendar) Delete(_ context.Context, event calendar.Event) error {
	c.deleted = event.ID
	c.events = slices.DeleteFunc(c.events, func(e calendar.Event) bool { return e.ID == event.ID })
	return nil
}

func fixture(t *testing.T) (*Model, *testCalendar) {
	now := time.Date(2026, 12, 23, 10, 20, 0, 0, time.FixedZone("JST", 9*3600))
	sunday := calendar.Sunday(now)
	c := &testCalendar{}
	for i, entry := range []struct {
		day, hour, minute, length int
		title                     string
	}{
		{0, 10, 0, 60, "朝市"}, {1, 9, 30, 90, "週次ミーティング"}, {2, 11, 15, 60, "新幹線で東京へ移動"},
		{3, 10, 0, 45, "朝会"}, {3, 12, 0, 90, "Lunch"}, {3, 12, 30, 15, "電話"},
		{4, 11, 0, 60, "取材"}, {5, 9, 45, 60, "振り返り"}, {6, 10, 30, 90, "美術館"},
	} {
		start := sunday.AddDate(0, 0, entry.day).Add(time.Duration(entry.hour*60+entry.minute) * time.Minute)
		c.events = append(c.events, calendar.Event{ID: fmt.Sprint(i), Start: start, End: start.Add(time.Duration(entry.length) * time.Minute), Title: entry.title, Description: "メモ\n\n予定の詳細です。"})
	}
	m := New(t.Context(), c, now)
	m.Update(m.fetch()())
	return m, c
}

func press(m *Model, key rune) tea.Cmd {
	k := tea.KeyPressMsg{Code: key}
	if key >= ' ' && key < 127 {
		k.Text = string(key)
	}
	_, cmd := m.Update(k)
	return cmd
}

func TestWeekNavigationAndStaleLoad(t *testing.T) {
	m, c := fixture(t)
	if m.selected != "3" || m.sunday.Day() != 20 || m.cursor.Day.Weekday() != 3 {
		t.Fatalf("initial %q %v", m.selected, m.sunday)
	}
	top := m.top
	press(m, 'j')
	if m.cursor.Hour != 11 || m.selected != "" || m.top != top {
		t.Fatalf("expected an empty hour after moving down, got %v %q", m.cursor, m.selected)
	}
	press(m, tea.KeyEnter)
	if m.screen != weekView {
		t.Fatal("opened details for an empty hour")
	}
	if press(m, 'e') != nil || m.busy || m.screen != weekView {
		t.Fatal("opened an editor for an empty hour")
	}
	press(m, tea.KeyUp)
	if m.selected != "3" {
		t.Fatalf("up: %s", m.selected)
	}
	old := press(m, 'r')
	press(m, 'l')
	press(m, tea.KeyRight)
	press(m, 'l')
	if m.selected != "8" || m.cursor.Hour != 10 || m.top != top {
		t.Fatal("Saturday was not selected")
	}
	cmd := press(m, tea.KeyRight)
	if cmd == nil || m.cursor.Day.Weekday() != 0 || m.sunday.Day() != 27 {
		t.Fatal("expected next week")
	}
	m.Update(cmd())
	m.Update(old())
	if len(m.events) != 0 || m.selected != "" || m.cursor.Hour != 10 || m.top != top {
		t.Fatal("stale response overwrote new week")
	}
	m.Update(press(m, 'h')())
	if m.cursor.Day.Weekday() != 6 || m.selected != "8" || len(c.fetches) != 4 {
		t.Fatalf("previous week: %d %q", m.cursor.Day.Weekday(), m.selected)
	}
	m.Update(press(m, 't')())
	if m.cursor.Day.Weekday() != 3 || m.selected != "3" {
		t.Fatal("today did not restore focus")
	}
}

func TestCursorIgnoresEventDistanceAndDuration(t *testing.T) {
	m, _ := fixture(t)
	day := calendar.Midnight(m.now)
	m.setEvents([]calendar.Event{
		{ID: "long", Start: day.Add(25 * time.Hour), End: day.Add(47 * time.Hour)},
		{ID: "late", Start: day.Add(68 * time.Hour), End: day.Add(69 * time.Hour)},
	})
	top := m.top
	check := func(hour, row int, id string) {
		t.Helper()
		if m.cursor.Hour != hour || m.top != row || m.selected != id {
			t.Fatalf("hour %d, top %d, focus %q, want %d, %d, %q", m.cursor.Hour, m.top, m.selected, hour, row, id)
		}
	}
	check(10, top, "")
	press(m, 'l')
	check(10, top, "long")
	press(m, 'l')
	check(10, top, "")
	press(m, 'h')
	press(m, 'j')
	check(11, top, "long")
	press(m, tea.KeyDown)
	check(12, top, "long")
	press(m, tea.KeyDown)
	check(13, top+4, "long")
	press(m, 'k')
	check(12, top+4, "long")
	press(m, tea.KeyLeft)
	check(12, top+4, "")
}

func TestWeekBoundaryKeepsLateHourAndGridPosition(t *testing.T) {
	m, c := fixture(t)
	m.Update(tea.WindowSizeMsg{Width: 188, Height: 51})
	next := m.sunday.AddDate(0, 0, 7)
	c.events = append(c.events, calendar.Event{ID: "holiday", AllDay: true, Start: next, End: next.AddDate(0, 0, 1)})
	press(m, tea.KeyEnd)
	for range 3 {
		press(m, 'l')
	}
	top := m.top
	row := func() int {
		view := ansi.Strip(m.View().Content)
		before, _, found := strings.Cut(view, center("23:00", gutter))
		if !found {
			t.Fatal("lost 23:00")
		}
		return strings.Count(before, "\n")
	}
	y := row()
	load := press(m, 'l')
	if m.top != top || row() != y {
		t.Fatal("grid moved during fetch")
	}
	m.Update(load())
	if m.top != top || row() != y || m.cursor.Hour != 23 || m.selected != "holiday" {
		t.Fatal("all-day banner changed the visible time range")
	}
}

func TestVerticalVisitsEveryEventBeforeMovingHour(t *testing.T) {
	m, _ := fixture(t)
	day := calendar.Midnight(m.now)
	start := day.Add(10 * time.Hour)
	m.setEvents([]calendar.Event{
		{ID: "late", Start: start.Add(45 * time.Minute), End: start.Add(time.Hour)},
		{ID: "b", Start: start, End: start.Add(30 * time.Minute)},
		{ID: "a", Start: start, End: start.Add(15 * time.Minute)},
		{ID: "pinned", AllDay: true, Start: day, End: day.AddDate(0, 0, 1)},
	})
	top := m.top
	check := func(hour int, id string) {
		t.Helper()
		if m.cursor.Hour != hour || m.selected != id || m.top != top {
			t.Fatalf("got %d %q top %d, want %d %q top %d", m.cursor.Hour, m.selected, m.top, hour, id, top)
		}
	}
	check(10, "a")
	press(m, 'j')
	check(10, "b")
	press(m, tea.KeyDown)
	check(10, "late")
	press(m, 'j')
	check(11, "pinned")
	press(m, 'k')
	check(10, "late")
	press(m, tea.KeyUp)
	check(10, "b")
	press(m, 'k')
	check(10, "a")
	press(m, 'k')
	check(9, "pinned")
	press(m, 'j')
	check(10, "a")
}

func TestVerticalDoesNotWrapAtMidnight(t *testing.T) {
	m, _ := fixture(t)
	day := calendar.Midnight(m.now)
	for _, hour := range []int{0, 23} {
		start := day.Add(time.Duration(hour) * time.Hour)
		m.setEvents([]calendar.Event{
			{ID: "a", Start: start, End: start.Add(time.Hour)},
			{ID: "b", Start: start, End: start.Add(time.Hour)},
		})
		press(m, tea.KeyHome)
		if hour == 23 {
			press(m, tea.KeyEnd)
		}
		if m.selected != "a" {
			t.Fatal("expected first event")
		}
		if hour == 0 {
			press(m, 'k')
			if m.selected != "a" {
				t.Fatal("wrapped before midnight")
			}
		}
		press(m, 'j')
		if hour == 23 {
			press(m, 'j')
		}
		if m.selected != "b" || m.cursor.Hour != hour {
			t.Fatalf("expected last event within %d:00", hour)
		}
	}
}

func TestCycleWithinHour(t *testing.T) {
	m, c := fixture(t)
	press(m, 'j')
	press(m, 'j')
	if m.selected != "4" || m.cursor.Hour != 12 {
		t.Fatal("expected first noon event")
	}
	cursor, top := m.cursor, m.top
	press(m, tea.KeyTab)
	if m.selected != "5" || m.cursor != cursor || m.top != top {
		t.Fatal("Tab should only change focus")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.selected != "4" {
		t.Fatal("Shift+Tab should restore the previous event")
	}
	press(m, tea.KeyTab)
	press(m, tea.KeyEnter)
	if m.screen != detailView || m.selected != "5" {
		t.Fatal("opened the wrong event")
	}
	c.events[5].Start = c.events[5].Start.Add(5 * time.Hour)
	c.events[5].End = c.events[5].End.Add(5 * time.Hour)
	m.Update(m.fetch()())
	if m.screen != weekView || m.cursor != cursor || m.top != top || m.selected != "4" {
		t.Fatal("refresh followed a moved event or kept stale details open")
	}
}

func TestSearchAndDetail(t *testing.T) {
	m, _ := fixture(t)
	press(m, ' ')
	press(m, 'f')
	if m.screen != searchView {
		t.Fatal("expected search")
	}
	var order string
	for _, e := range m.matches() {
		order += e.ID
	}
	if order != "345678012" {
		t.Fatalf("order: %s", order)
	}
	press(m, 'l')
	m.Update(tea.PasteMsg{Content: "uN メモ"})
	if len(m.matches()) != 1 {
		t.Fatalf("query: %q", m.query)
	}
	press(m, tea.KeyEnter)
	if m.selected != "4" || m.screen != detailView {
		t.Fatal("wrong detail")
	}
	press(m, tea.KeyEsc)
	if m.screen != weekView {
		t.Fatal("expected week")
	}
	press(m, ' ')
	press(m, 'f')
	press(m, tea.KeyDown)
	press(m, tea.KeyDown)
	press(m, tea.KeyEnter)
	if m.selected != "5" {
		t.Fatalf("selected %q", m.selected)
	}
}

func TestInsertAndFocusNewEvent(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		m, c := fixture(t)
		if !occupied {
			press(m, 'j')
		}
		cursor, top := m.cursor, m.top
		before := slices.Clone(c.events)
		if cmd := press(m, 'i'); cmd == nil || !m.busy || m.screen != weekView {
			t.Fatal("insert did not open the editor from the week")
		}
		draft, _ := cursor.NewEvent()
		draft.Title = "New event"
		_, save := m.Update(editedMsg{kind: createEvent, event: &draft, saved: true})
		if save == nil || !m.busy || m.screen != weekView {
			t.Fatal("expected a pending create in the week view")
		}
		_, reload := m.Update(save())
		if reload == nil || m.selected != "created" || m.notice != "Event created." {
			t.Fatalf("new event missing before refresh: %q %q", m.selected, m.notice)
		}
		m.Update(reload())
		card, ok := m.current()
		if !ok || card.ID != "created" || card.ETag != "version1" || card.Title != draft.Title ||
			m.screen != weekView || m.cursor != cursor || m.top != top || m.busy {
			t.Fatalf("lost newly created event on refresh: %+v", card)
		}
		if c.updated != "" || len(c.events) != len(before)+1 || !slices.Equal(c.events[:len(before)], before) {
			t.Fatal("insert changed another event")
		}
	}
}

func TestInsertCancelledOrFailed(t *testing.T) {
	m, c := fixture(t)
	cursor, top, selected := m.cursor, m.top, m.selected
	for _, msg := range []editedMsg{
		{kind: createEvent},
		{kind: createEvent, saved: true},
		{kind: createEvent, err: errors.New("editor failed")},
	} {
		press(m, 'i')
		_, cmd := m.Update(msg)
		if cmd != nil || m.busy || m.screen != weekView || m.selected != selected || m.cursor != cursor || m.top != top {
			t.Fatalf("cancelled insert changed the week: %+v", msg)
		}
	}
	press(m, 'i')
	m.Update(changedMsg{kind: createEvent, err: errors.New("write failed")})
	if m.busy || m.screen != weekView || m.selected != selected || m.notice != "write failed" || len(c.fetches) != 1 {
		t.Fatal("failed insert should preserve the week and show the error")
	}
	press(m, ' ')
	press(m, 'f')
	press(m, 'i')
	if m.query != "i" || m.busy {
		t.Fatal("typing i in search should filter results")
	}
}

func TestMutationsRefetch(t *testing.T) {
	m, c := fixture(t)
	press(m, tea.KeyEnter)
	if press(m, 'e') == nil || !m.busy {
		t.Fatal("editor not started")
	}
	event := c.events[3]
	event.Title = "変更後"
	event.Start = event.Start.AddDate(0, 0, 7)
	event.End = event.End.AddDate(0, 0, 7)
	_, save := m.Update(editedMsg{event: &event})
	if m.screen != weekView || !m.busy {
		t.Fatal("expected to see the week while waiting for the provider")
	}
	_, reload := m.Update(save())
	m.Update(reload())
	if c.updated != "3" || len(c.fetches) != 2 || m.screen != weekView || m.selected != "3" || m.sunday.Day() != 27 {
		t.Fatal("failed to follow edit")
	}
	press(m, tea.KeyEnter)
	if cmd := press(m, 'd'); cmd != nil || !m.deleting {
		t.Fatal("should wait for second d")
	}
	press(m, tea.KeyEsc)
	press(m, tea.KeyEnter)
	press(m, 'd')
	del := press(m, 'd')
	_, reload = m.Update(del())
	m.Update(reload())
	if c.deleted != "3" || len(c.fetches) != 3 || len(m.events) != 0 || m.screen != weekView {
		t.Fatal("failed to refresh after delete")
	}
}

func TestEditFromWeekReturnsToSelection(t *testing.T) {
	m, c := fixture(t)
	day := calendar.Midnight(m.now)
	m.setEvents(append(c.events, calendar.Event{ID: "holiday", AllDay: true, Start: day, End: day.AddDate(0, 0, 1)}))
	press(m, tea.KeyTab)
	card, ok := m.current()
	if !ok || card.ID != "holiday" {
		t.Fatal("expected to focus the all-day event")
	}
	cursor, top := m.cursor, m.top
	if _, cmd := m.Update(tea.KeyPressMsg{Code: 'e', Text: "e", IsRepeat: true}); cmd != nil || m.busy {
		t.Fatal("auto-repeat started an edit")
	}
	for _, msg := range []editedMsg{{}, {saved: true}, {err: errors.New("editor failed")}} {
		if press(m, 'e') == nil || !m.busy || m.screen != weekView {
			t.Fatal("expected to edit directly from the week")
		}
		_, cmd := m.Update(msg)
		if cmd != nil || m.busy || m.screen != weekView || m.cursor != cursor || m.top != top || m.selected != card.Key() {
			t.Fatalf("edit without a write lost the week selection: %+v", msg)
		}
	}
	if m.notice != "editor failed" || c.updated != "" {
		t.Fatal("expected an editor error without an update")
	}
	press(m, 'e')
	m.Update(editedMsg{event: &card.Event, saved: true})
	m.Update(changedMsg{event: card.Event, err: errors.New("write failed")})
	if m.busy || m.screen != weekView || m.selected != card.Key() || m.notice != "write failed" {
		t.Fatal("failed update should show the error on the original week")
	}
}

func TestSaveFromOverlappingEvent(t *testing.T) {
	m, c := fixture(t)
	press(m, 'j')
	press(m, 'j')
	press(m, 'j')
	if m.selected != "5" {
		t.Fatal("expected the second noon event")
	}
	cursor, top := m.cursor, m.top
	press(m, tea.KeyEnter)
	press(m, 'e')
	event := c.events[5]
	event.Title = "Updated"
	_, save := m.Update(editedMsg{event: &event, saved: true})
	_, refresh := m.Update(save())
	m.Update(refresh())
	if m.screen != weekView || m.cursor != cursor || m.top != top || m.selected != "5" || c.updated != "5" {
		t.Fatal("save lost the focused event or the visible hour")
	}
	press(m, tea.KeyEnter)
	press(m, 'e')
	_, cmd := m.Update(editedMsg{saved: true})
	if m.screen != weekView || m.busy || cmd != nil {
		t.Fatal("unchanged save should return to the week without a request")
	}
	press(m, tea.KeyEnter)
	press(m, 'e')
	m.Update(editedMsg{event: &event, saved: true})
	m.Update(changedMsg{event: event, err: errors.New("failed")})
	if m.screen != detailView || m.busy || m.notice != "failed" {
		t.Fatal("failed save should show the error in details")
	}
}

func TestClippingAndOverlap(t *testing.T) {
	m, c := fixture(t)
	day := m.days[3].timed
	if day[0].lanes != 1 || day[1].lanes != 2 || day[2].lane != 1 || day[2].Count != 1 {
		t.Errorf("lanes: %+v", day)
	}
	overnight := calendar.Event{ID: "night", Start: m.sunday.Add(-time.Hour), End: m.sunday.Add(30 * time.Minute)}
	m.setEvents(append(c.events, overnight))
	b := m.days[0].timed[0]
	if b.First.Index != 0 || b.EndIndex() != 2 || b.ID != "night" {
		t.Errorf("overnight: %+v", b)
	}
}

func TestViewDimensions(t *testing.T) {
	m, c := fixture(t)
	d := calendar.Midnight(m.now)
	e := calendar.Event{ID: "allday", Title: "締め切り", AllDay: true, Start: d, End: d.AddDate(0, 0, 1)}
	c.events[3].Description += "\n" + strings.Repeat("▶ 長文👨‍👩‍👧‍👦", 80) + "\x1b[2J\t"
	m.setEvents(append(c.events, e))
	for _, size := range [][2]int{{120, 30}, {80, 24}, {56, 12}, {93, 36}, {188, 51}, {160, 101}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, screen := range []screen{weekView, searchView, detailView} {
			m.screen = screen
			content := m.View().Content
			if strings.Contains(content, "\x1b[2J") {
				t.Fatal("calendar text contains escape sequence")
			}
			lines := strings.Split(content, "\n")
			if len(lines) != size[1] {
				t.Errorf("height %d, want %d", len(lines), size[1])
			}
			for i, line := range lines {
				if w := ansi.StringWidth(line); w != size[0] {
					t.Fatalf("%v screen %d row %d width %d: %q", size, screen, i, w, ansi.Strip(line))
				}
			}
			if size[0] == 120 && screen != detailView {
				t.Log("\n" + ansi.Strip(content))
			}
		}
	}
}

func TestCalendarLabelsAndEventText(t *testing.T) {
	m, c := fixture(t)
	c.events[3].Title = "朝会 ☕"
	m.setEvents(c.events)
	if got := ansi.Strip(m.status()); !strings.Contains(got, "朝会 ☕") {
		t.Fatalf("event title changed: %q", got)
	}
	press(m, tea.KeyEnter)
	press(m, 'd')
	if got := strings.TrimSpace(ansi.Strip(m.status())); got != "Press d again to delete this event." {
		t.Errorf("delete prompt: %q", got)
	}
	press(m, tea.KeyEsc)
	press(m, ' ')
	press(m, 'f')
	m.Update(tea.PasteMsg{Content: "unmatched"})
	if !strings.Contains(ansi.Strip(m.View().Content), "No matching events") {
		t.Error("missing empty search message")
	}
}

func TestPollKeepsScrollAndSelection(t *testing.T) {
	m, c := fixture(t)
	press(m, 'j')
	press(m, 'j')
	press(m, tea.KeyTab)
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	top := m.top
	_, cmd := m.Update(pollMsg(m.now.Add(10 * time.Second)))
	batch := cmd().(tea.BatchMsg)
	if !m.loading || len(batch) != 2 {
		t.Fatal("expected fetch and next tick")
	}
	m.Update(batch[0]())
	if m.selected != "5" || m.cursor.Hour != 12 || m.top != top || len(c.fetches) != 2 {
		t.Fatalf("poll moved focus: %s, row %d, want %d", m.selected, m.top, top)
	}
}

func TestPollDuringEditIsIgnored(t *testing.T) {
	m, c := fixture(t)
	late := press(m, 'r')
	press(m, tea.KeyEnter)
	press(m, 'e')
	c.events = nil
	m.Update(late())
	if m.selected != "3" || m.screen != weekView || !m.busy {
		t.Fatal("in-flight fetch changed selection")
	}
	m.Update(editedMsg{})
	if m.busy || m.screen != detailView {
		t.Fatal("cancelled editor did not return to details")
	}
}
