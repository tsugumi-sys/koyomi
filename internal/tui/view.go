package tui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func ink(index uint8) ansi.Style {
	return ansi.NewStyle().ForegroundColor(ansi.IndexedColor(index))
}

const cursorColor = 78

var (
	muted           = ink(245)
	grid            = ink(239)
	accent          = ink(111).Bold()
	red             = ink(203).Bold()
	eventFrame      = ink(255)
	cursorFrame     = ink(cursorColor)
	cursorUnderline = ansi.NewStyle().Underline(true).UnderlineColor(ansi.IndexedColor(cursorColor))
	cursorText      = cursorFrame.Bold()
	heading         = ansi.NewStyle().Bold()
	chosen          = ink(232).BackgroundColor(ansi.IndexedColor(153)).Bold()
)

// Never interpret terminal control characters from an external calendar.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func singleLine(s string) string { return strings.ReplaceAll(clean(s), "\n", " ") }

func title(e calendar.Event) string {
	if e.Title == "" {
		return "(Untitled)"
	}
	return singleLine(e.Title)
}

func when(e calendar.Event) string {
	end := e.End
	if e.AllDay {
		end = end.AddDate(0, 0, -1)
		if e.Start.Equal(end) {
			return e.Start.Format("2006/01/02 (Mon) All day")
		}
		return e.Start.Format("2006/01/02") + " – " + end.Format("2006/01/02") + " All day"
	}
	span := e.Start.Format("2006/01/02 (Mon) 15:04") + " – "
	if calendar.Midnight(e.Start).Equal(calendar.Midnight(end)) {
		return span + end.Format("15:04")
	}
	return span + end.Format("2006/01/02 15:04")
}

func fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = ansi.Truncate(text, width, "…")
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

func center(text string, width int) string {
	return fit(strings.Repeat(" ", max(0, (width-ansi.StringWidth(text))/2))+text, width)
}

func (m *Model) header(width int) string {
	start, end := m.sunday, m.sunday.AddDate(0, 0, 6)
	to := end.Format("01/02")
	if end.Year() != start.Year() {
		to = end.Format("2006/01/02")
	}
	left := accent.Styled(" koyomi ") + "  " + heading.Styled(start.Format("2006/01/02")+" – "+to)
	right := muted.Styled(m.now.Location().String()) + "  " + m.now.Format("15:04") + " "
	if m.loading && ansi.StringWidth(left+right)+11 <= width {
		right = muted.Styled("Syncing…  ") + right
	}
	return fit(left, width-ansi.StringWidth(right)) + right
}

func (m *Model) status() string {
	switch {
	case m.busy:
		return accent.Styled(" Updating calendar…")
	case m.deleting:
		return red.Styled(" Press d again to delete this event.")
	case m.leader:
		return accent.Styled(" Press f to search this week.")
	case m.notice != "":
		return heading.Styled(" " + singleLine(m.notice))
	case m.problem != "":
		return red.Styled(" " + singleLine(m.problem))
	case m.screen == searchView:
		return muted.Styled(" Filter by title, description, date or time")
	case m.screen == detailView:
		return muted.Styled(" " + m.sunday.Location().String())
	}
	cards := m.candidates()
	for i, b := range cards {
		if b.ID != m.selected {
			continue
		}
		count := ""
		if len(cards) > 1 {
			count = muted.Styled(fmt.Sprintf("   Tab %d/%d", i+1, len(cards)))
		}
		return cursorText.Styled(" "+when(b.Event)) + "   " + heading.Styled(title(b.Event)) + count
	}
	if m.loading {
		return muted.Styled(" Loading events…")
	}
	return cursorText.Styled(fmt.Sprintf(" %s %02d:00 – %02d:00", m.cursor.Day.Format("2006/01/02 (Mon)"), m.cursor.Hour, m.cursor.Hour+1)) + muted.Styled("   No events")
}

func (m *Model) help(width int) string {
	switch m.screen {
	case detailView:
		return " e Edit   dd Delete   j/k Scroll   Esc Back   q Quit"
	case searchView:
		return " ↑↓ Select   Enter Details   Ctrl+U Clear   Esc Back"
	}
	help := " h/l Day  j/k Event or hour  PgUp/PgDn Scroll  i New  Enter Details  Space f Search  q Quit"
	if ansi.StringWidth(help) > width {
		help = " hjkl Move  PgUp/PgDn Scroll  i New  Enter Details  Space f Search  q Quit"
	}
	if ansi.StringWidth(help) > width {
		return " hjkl Move  ^U/^D Scroll  i New  Enter Open  Space f  q"
	}
	for _, hint := range []string{"  Tab Cycle", "  r Refresh", "  t Today", "  Ctrl+U/D Half page"} {
		if ansi.StringWidth(help+hint) <= width {
			help += hint
		}
	}
	return help
}

func (m *Model) View() tea.View {
	var lines []string
	if m.width < 56 || m.height < 12 {
		lines = []string{fit("Resize to at least 56 columns × 12 rows.", m.width)}
	} else {
		x, y := 0, 0
		var body []string
		if m.screen == weekView {
			x = min(gutter, (m.width-56)/12)
			// The time labels occupy the left margin on wide terminals.
			body = m.weekLines(m.width - x)
			y = (m.height - 3 - len(body)) / 2
		}
		width := m.width - 2*x
		margin := strings.Repeat(" ", x)
		inset := func(line string) string { return margin + fit(line, width) + margin }
		blank := strings.Repeat(" ", m.width)
		for range y {
			lines = append(lines, blank)
		}
		lines = append(lines, inset(m.header(width)))
		switch m.screen {
		case weekView:
			for _, line := range body {
				lines = append(lines, line+margin)
			}
		case searchView:
			lines = append(lines, m.searchLines()...)
		case detailView:
			b, _ := m.current()
			lines = append(lines, panel(detailLines(b.Event, m.width-6), m.width, m.height-3, m.scroll)...)
		}
		lines = append(lines, inset(m.status()), muted.Styled(inset(m.help(width))))
		for len(lines) < m.height {
			lines = append(lines, blank)
		}
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	if m.screen == weekView {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}

func detailLines(e calendar.Event, width int) []string {
	var lines []string
	for _, s := range strings.Split(ansi.Hardwrap(title(e), width, false), "\n") {
		lines = append(lines, heading.Styled(s))
	}
	for _, s := range strings.Split(ansi.Hardwrap(when(e), width, false), "\n") {
		lines = append(lines, accent.Styled(s))
	}
	lines = append(lines, "", grid.Styled(strings.Repeat("─", width)), "")
	description := clean(e.Description)
	if description == "" {
		description = "No description"
	}
	return append(lines, strings.Split(ansi.Hardwrap(description, width, true), "\n")...)
}

func (m *Model) detailHeight() int { return max(1, m.height-5) }

func panel(content []string, width, height, offset int) []string {
	offset = min(offset, max(0, len(content)-(height-2)))
	lines := []string{grid.Styled("╭" + strings.Repeat("─", width-2) + "╮")}
	for i := offset; i < offset+height-2; i++ {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		lines = append(lines, grid.Styled("│  ")+fit(line, width-6)+grid.Styled("  │"))
	}
	return append(lines, grid.Styled("╰"+strings.Repeat("─", width-2)+"╯"))
}

func (m *Model) searchLines() []string {
	results := m.matches()
	left := m.width / 2
	w := left - 6
	count := fmt.Sprintf(" %d/%d", len(results), len(m.events))
	input := fit(m.query+"▏", w-len(count)) + muted.Styled(count)
	list := []string{input, grid.Styled(strings.Repeat("─", w))}
	var detail []string
	if len(results) == 0 {
		list = append(list, muted.Styled("No matching events"))
	} else {
		selected := min(m.result, len(results)-1)
		detail = detailLines(results[selected], m.width-left-6)
		visible := m.detailHeight() - len(list)
		start := max(0, selected-visible+1)
		for i := start; i < min(start+visible, len(results)); i++ {
			e := results[i]
			stamp := e.Start.Format("01/02 15:04")
			if e.AllDay {
				stamp = e.Start.Format("01/02 All day")
			}
			label := fit(stamp+"  "+title(e), w-2)
			if i == selected {
				list = append(list, chosen.Styled("  "+label))
			} else {
				list = append(list, "  "+label)
			}
		}
	}
	lines := panel(list, left, m.height-3, 0)
	for i, right := range panel(detail, m.width-left, m.height-3, 0) {
		lines[i] += right
	}
	return lines
}
