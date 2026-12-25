package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func TestFixedHourSpacing(t *testing.T) {
	m, _ := fixture(t)
	for _, size := range [][2]int{{188, 51}, {80, 24}, {56, 12}, {160, 110}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		press(m, tea.KeyHome)
		for {
			view := ansi.Strip(m.View().Content)
			lines := strings.Split(view, "\n")
			if len(lines) != size[1] || !strings.Contains(view, "Scroll") || !strings.Contains(view, "e Edit") {
				t.Fatalf("%v: missing scroll or edit hint, or wrong screen height", size)
			}
			// Check actual rendered labels, including the lower boundary.
			top := -1
			for i, line := range lines {
				if strings.HasPrefix(line, center(fmt.Sprintf("%02d:00", m.top/4), gutter)) {
					top = i
					break
				}
			}
			if top < 0 || top+m.visibleSlots() >= len(lines) {
				t.Fatalf("%v: time grid out of bounds at slot %d", size, m.top)
			}
			for r := 0; r <= m.visibleSlots(); r++ {
				want := ""
				if r%4 == 0 {
					want = fmt.Sprintf("%02d:00", (m.top+r)/4)
				}
				if line := lines[top+r]; !strings.HasPrefix(line, center(want, gutter)) {
					t.Fatalf("%v: expected %q at slot %d, got %q", size, want, m.top+r, line)
				}
			}
			if m.top+m.visibleSlots() == 96 {
				break
			}
			prev := m.top
			press(m, tea.KeyPgDown)
			if m.top <= prev || m.top+m.visibleSlots() > 96 {
				t.Fatalf("page down from %d to %d", prev, m.top)
			}
		}
	}
}

func TestScrollAndSelection(t *testing.T) {
	m, _ := fixture(t)
	start := calendar.Midnight(m.now)
	end := start.AddDate(0, 0, 1)
	m.setEvents([]calendar.Event{
		{ID: "all", Title: "Holiday", AllDay: true, Start: start, End: end},
		{ID: "early", Title: "AM", Start: start, End: start.Add(15 * time.Minute)},
		{ID: "late", Title: "PM", Start: end.Add(-15 * time.Minute), End: end},
	})
	if m.View().MouseMode == tea.MouseModeNone || m.cursor.Hour != 10 || m.selected != "all" {
		t.Fatalf("unexpected initial selection at 10:00: %d, %q", m.top, m.selected)
	}
	press(m, tea.KeyHome)
	check := func(top int, id string) {
		t.Helper()
		if m.top != top || m.selected != id {
			t.Fatalf("got row %d, event %q, want %d, %q", m.top, m.selected, top, id)
		}
	}
	check(0, "early")
	page := m.visibleSlots()
	press(m, tea.KeyPgDown)
	check(page, "all")
	m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	check(page+page/2, "all")
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	check(page, "all")
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	check(page+1, "all")
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	press(m, tea.KeyPgUp)
	press(m, tea.KeyPgUp)
	check(0, "all")
	press(m, tea.KeyEnd)
	check(96-page, "late")
	press(m, tea.KeyPgDown)
	check(96-page, "late")
	for _, size := range [][2]int{{188, 51}, {56, 12}, {160, 110}, {80, 24}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		check(96-m.visibleSlots(), "late")
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "24:00") || !strings.Contains(view, "PM") || !strings.Contains(view, " All day") {
			t.Fatalf("%v: last slot or all-day header missing", size)
		}
	}
	press(m, 'k')
	check(96-page, "all")
	press(m, tea.KeyEnd)
	check(96-page, "late")
	press(m, ' ')
	press(m, 'f')
	m.Update(tea.PasteMsg{Content: "AM"})
	press(m, tea.KeyEnter)
	press(m, tea.KeyEsc)
	check(0, "early")
}

func TestVisibleEventsKeepTimeAndLanes(t *testing.T) {
	start := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	cards := layout(start, []calendar.Event{
		{ID: "a", Title: "朝", Start: start, End: start.Add(90 * time.Minute)},
		{ID: "b", Title: "昼", Start: start.Add(time.Hour), End: start.Add(75 * time.Minute)},
		{ID: "c", Title: "夜", Start: start.Add(75 * time.Minute), End: start.Add(150 * time.Minute)},
	})[0].timed
	visible := visibleCards(cards, 4, 4)
	if len(visible) != 3 || visible[0].First.Index != 4 || visible[0].Count != 2 ||
		visible[1].Count != 1 || visible[2].First.Index != 5 || visible[2].EndIndex() != 8 ||
		visible[1].lane != visible[2].lane || cards[0].First.Index != 0 {
		t.Fatalf("incorrect clipping: %+v", visible)
	}
	if got := ansi.Strip(timedCell(visible, 4, 24, "b", grid, " ")); !strings.Contains(got, "朝") || !strings.Contains(got, "昼") {
		t.Fatalf("overlapping events should share a row: %q", got)
	}
	if got := ansi.Strip(timedCell(visible, 4, 5, "b", grid, " ")); !strings.Contains(got, "昼") || ansi.StringWidth(got) != 5 {
		t.Fatalf("narrow column should prioritize the selection: %q", got)
	}
}

func TestEventFramesAndCursor(t *testing.T) {
	b := eventCard{Event: calendar.Event{Title: "朝会"}}
	for _, selected := range []bool{false, true} {
		frame := eventFrame
		if selected {
			frame = cursorFrame
		}
		for _, height := range []int{1, 2, 3, 4, 9} {
			for line := 0; line < height; line++ {
				got := blockLine(b, line, height, 24, selected, false)
				if strings.Contains(got, "›") || strings.Contains(got, "48;5;") || !strings.Contains(got, frame.String()) {
					t.Errorf("unexpected event style: %q", got)
				}
			}
		}
	}
	m, _ := fixture(t)
	for _, day := range []int{0, 3, 6} {
		m.cursor.Day = m.sunday.AddDate(0, 0, day)
		m.focusFirst()
		for _, hour := range []int{10, 11} {
			m.cursor.Hour = hour
			m.focusFirst()
			lines := m.weekLines(m.width)
			if strings.Count(strings.Join(lines, "\n"), cursorFrame.Styled(cursorPointer)) != 1 {
				t.Fatalf("expected one green cursor pointer on day %d at %d:00", day, hour)
			}
			for i, line := range lines {
				q := m.top + i - 1 - allDayRows
				if strings.ContainsAny(line, "┏┓┗┛┃") {
					t.Errorf("unexpected cursor box on day %d: %q", day, ansi.Strip(line))
				}
				hasLine := strings.Contains(line, cursorRule) || strings.Contains(line, "58;5;78")
				if hasLine != (q == hour*4) {
					t.Errorf("day %d hour %d: unexpected cursor at block %d: %q", day, hour, q, line)
				}
			}
			if view := m.View().Content; strings.Contains(view, "›") || strings.Contains(view, "48;5;") {
				t.Errorf("unexpected marker or background on day %d", day)
			}
		}
	}
}

func TestCursorLineStaysInOneColumn(t *testing.T) {
	m, _ := fixture(t)
	m.setEvents(nil)
	// Include the case where the current-time dot shares the same divider.
	m.now = m.now.Truncate(time.Hour)
	for _, day := range []int{0, 3, 6} {
		m.cursor.Day = m.sunday.AddDate(0, 0, day)
		for _, hour := range []int{0, 10, 12, 23} {
			m.cursor.Hour = hour
			m.adjustWeek()
			const dayWidth = 12
			lines := m.weekLines(gutter + 8 + 7*dayWidth)
			line := lines[1+allDayRows+hour*4-m.top]
			before, _, found := strings.Cut(ansi.Strip(line), "▶\ufe0e"+strings.Repeat(cursorRule, dayWidth))
			if !found || ansi.StringWidth(before) != gutter+day*(dayWidth+1) || strings.Count(line, cursorRule) != dayWidth {
				t.Fatalf("cursor on day %d at %d: %q", day, hour, ansi.Strip(line))
			}
		}
	}
}

func TestCursorKeepsShortEventText(t *testing.T) {
	card := eventCard{Event: calendar.Event{Title: "朝会"}}
	for _, width := range []int{8, 24} {
		got := blockLine(card, 0, 1, width, true, true)
		if !strings.Contains(ansi.Strip(got), "朝会") || !strings.Contains(got, "58;5;78") || ansi.StringWidth(got) != width {
			t.Fatalf("cursor should underline the short event: %q", got)
		}
	}
}

func TestBlockSpacing(t *testing.T) {
	start := time.Date(2026, 12, 23, 8, 30, 0, 0, time.UTC)
	b := eventCard{Event: calendar.Event{Title: "朝会", Start: start, End: start.Add(2 * time.Hour)}}
	for line, bounds := range [][2]string{{" ╭", "╮ "}, {" │  朝会", "  │ "}, {" │  08:30–10:30", "  │ "}, {" ╰", "╯ "}} {
		got := ansi.Strip(blockLine(b, line, 4, 24, false, false))
		if !strings.HasPrefix(got, bounds[0]) || !strings.HasSuffix(got, bounds[1]) || ansi.StringWidth(got) != 24 {
			t.Errorf("line %d: %q", line, got)
		}
	}
	if got := ansi.Strip(blockLine(b, 0, 1, 24, false, false)); !strings.Contains(got, "朝会  08:30") {
		t.Errorf("single row: %q", got)
	}
}
