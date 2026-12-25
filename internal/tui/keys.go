package tui

import (
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func (m *Model) key(key tea.KeyPressMsg) tea.Cmd {
	k := key.String()
	if m.screen == searchView {
		m.searchKey(key)
		return nil
	}
	if k == "q" {
		return tea.Quit
	}
	if m.screen == accountView {
		switch k {
		case "esc":
			m.screen = weekView
		case "j", "down":
			m.target = min(m.target+1, len(m.accounts)-1)
		case "k", "up":
			m.target = max(m.target-1, 0)
		case "enter":
			return m.createDraft()
		}
		return nil
	}
	if m.screen == detailView {
		if key.IsRepeat && k == "d" {
			return nil
		}
		return m.detailKey(k)
	}
	leader := m.leader
	m.leader = false
	switch k {
	case " ", "space":
		m.leader = true
	case "f":
		if leader {
			m.screen, m.query, m.result = searchView, "", 0
		}
	case "h", "left":
		return m.horizontal(-1)
	case "l", "right":
		return m.horizontal(1)
	case "j", "down":
		m.vertical(1)
	case "k", "up":
		m.vertical(-1)
	case "tab":
		m.stepFocus(1, true)
	case "shift+tab":
		m.stepFocus(-1, true)
	case "pgup":
		m.scrollWeek(-m.visibleSlots())
	case "pgdown":
		m.scrollWeek(m.visibleSlots())
	case "ctrl+u":
		m.scrollWeek(-m.visibleSlots() / 2)
	case "ctrl+d":
		m.scrollWeek(m.visibleSlots() / 2)
	case "home":
		m.vertical(-24)
	case "end":
		m.vertical(24)
	case "i":
		if key.IsRepeat {
			break
		}
		if len(m.accounts) > 1 {
			m.screen = accountView
			break
		}
		return m.createDraft()
	case "e":
		if card, ok := m.current(); ok && !key.IsRepeat {
			return m.edit(updateEvent, card.Event)
		}
	case "enter":
		if _, ok := m.current(); ok {
			m.screen, m.scroll = detailView, 0
		}
	case "t":
		m.goTo(m.now)
		return m.fetch()
	case "r":
		return m.fetch()
	}
	return nil
}

func (m *Model) createDraft() tea.Cmd {
	account := m.accounts[m.target]
	if account.Err != nil {
		m.notice = account.Err.Error()
		return nil
	}
	draft, ok := m.cursor.NewEvent()
	if !ok {
		m.notice = "This hour does not exist in the selected time zone."
		return nil
	}
	draft.Account = account.ID
	return m.edit(createEvent, draft)
}

func (m *Model) horizontal(step int) tea.Cmd {
	m.cursor = m.cursor.MoveDays(step)
	sunday := calendar.Sunday(m.cursor.Day)
	if !sunday.Equal(m.sunday) {
		m.sunday = sunday
		m.events, m.days, m.selected = nil, [7]day{}, ""
		m.problem = ""
		m.adjustWeek()
		return m.fetch()
	}
	m.focusFirst()
	return nil
}

func (m *Model) vertical(step int) {
	if (step == 1 || step == -1) && m.stepFocus(step, false) {
		return
	}
	next := m.cursor.MoveHours(step)
	if next == m.cursor {
		return
	}
	m.cursor = next
	m.adjustWeek()
	// Entering from below should retrace the same sequence in reverse.
	if step == -1 {
		cards := m.days[next.Day.Weekday()].timedAt(next)
		if len(cards) > 0 {
			m.selected = cards[len(cards)-1].Key()
			return
		}
	}
	m.focusFirst()
}

func (m *Model) detailKey(k string) tea.Cmd {
	b, ok := m.current()
	pending := m.deleting
	m.deleting = false
	if !ok || k == "esc" {
		m.screen = weekView
		return nil
	}
	switch k {
	case "r":
		return m.fetch()
	case "j", "down":
		m.scroll = min(m.scroll+1, max(0, len(m.detailLines(b.Event, max(m.width-6, 1)))-m.detailHeight()))
	case "k", "up":
		m.scroll = max(0, m.scroll-1)
	case "e":
		return m.edit(updateEvent, b.Event)
	case "d":
		if pending {
			return m.change(deleteEvent, b.Event)
		}
		m.deleting = true
	}
	return nil
}

func (m *Model) searchKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "esc":
		m.screen = weekView
	case "enter":
		results := m.matches()
		if m.result >= len(results) {
			return
		}
		m.locate(results[m.result])
		m.screen, m.scroll = detailView, 0
	case "down", "ctrl+n", "ctrl+j":
		if m.result+1 < len(m.matches()) {
			m.result++
		}
	case "up", "ctrl+p", "ctrl+k":
		m.result = max(0, m.result-1)
	case "backspace":
		_, n := utf8.DecodeLastRuneInString(m.query)
		m.query, m.result = m.query[:len(m.query)-n], 0
	case "ctrl+u":
		m.query, m.result = "", 0
	default:
		if key.Text != "" {
			m.query += singleLine(key.Text)
			m.result = 0
		}
	}
}
