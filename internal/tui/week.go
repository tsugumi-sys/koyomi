package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

const (
	gutter = 8
	// Reserve the same space while loading and across week boundaries.
	allDayRows = 2
)

func (m *Model) dayHeader(i, width int) string {
	date := m.sunday.AddDate(0, 0, i)
	label := strings.ToUpper(date.Format("Mon 02"))
	if width < 6 {
		label = label[:2] + label[3:]
	}
	if i == int(m.cursor.Day.Weekday()) {
		return cursorText.Styled(center(label, width))
	}
	if calendar.Midnight(m.now).Equal(date) {
		return accent.Styled(center(label, width))
	}
	return muted.Styled(center(label, width))
}

// Reserve the header, weekday labels, bottom rule, status and help.
// Whole hours fit between the pinned headings and footer.
func (m *Model) visibleSlots() int {
	available := m.height - 5 - allDayRows
	if available >= 30 {
		available -= 2
	}
	return min(slots, max(1, available/slotsPerHour)*slotsPerHour)
}

func (m *Model) setTop(top int) {
	m.top = max(0, min(top, slots-m.visibleSlots()))
}

// Scrolling keeps the cursor on the same hour until that hour would
// leave the viewport. Then it follows the nearest fully visible hour.
func (m *Model) scrollWeek(delta int) {
	rows := m.visibleSlots()
	if rows == slotsPerHour && delta != 0 {
		// The smallest viewport has room for exactly one whole hour.
		if delta < 0 {
			delta = min(-slotsPerHour, delta)
		} else {
			delta = max(slotsPerHour, delta)
		}
	}
	m.setTop(m.top + delta)
	first := (m.top + slotsPerHour - 1) / slotsPerHour
	last := (m.top+rows)/slotsPerHour - 1
	hour := min(last, max(first, m.cursor.Hour))
	if hour != m.cursor.Hour {
		m.cursor.Hour = hour
		m.focusFirst()
	}
}

// Only the cursor controls automatic scrolling, never the focused event.
func (m *Model) adjustWeek() {
	hour := m.cursor.Blocks()
	m.setTop(min(hour.First.Index, max(m.top, hour.EndIndex()-m.visibleSlots())))
}

type gridRow struct {
	label, left, divider, right, fill string
}

// Use text presentation for the pointer so it fits the one-cell divider.
const (
	cursorPointer = "▶\ufe0e"
	cursorRule    = "━"
)

func timeAxis(top, rows int) []gridRow {
	axis := make([]gridRow, rows+1)
	for i := range axis {
		q := top + i
		if q%slotsPerHour != 0 {
			axis[i] = gridRow{"", "│", "│", "│", " "}
			continue
		}
		label := fmt.Sprintf("%02d:00", q/slotsPerHour)
		switch i {
		case 0:
			axis[i] = gridRow{label, "╭", "┬", "╮", "─"}
		case rows:
			axis[i] = gridRow{label, "╰", "┴", "╯", "─"}
		default:
			axis[i] = gridRow{label, "├", "┼", "┤", "─"}
		}
	}
	return axis
}

func (m *Model) weekLines(width int) []string {
	first := 1 + allDayRows
	rows := m.visibleSlots()
	axis := timeAxis(m.top, rows)
	lines := make([]string, first+len(axis))
	lines[0] = muted.Styled(center(m.cursor.Day.Format("MST"), gutter))
	for r := 0; r < allDayRows; r++ {
		lines[1+r] = strings.Repeat(" ", gutter)
		for _, d := range m.days {
			if len(d.allDay) > r {
				lines[1+r] = muted.Styled(" All day")
				break
			}
		}
	}
	cursorRow := m.cursor.Blocks().First.Index - m.top
	column := int(m.cursor.Day.Weekday())
	for r, row := range axis {
		style := muted
		if r == cursorRow {
			style = cursorText
		}
		lines[first+r] = style.Styled(center(row.label, gutter))
	}

	nowRow := calendar.BlockAt(m.now).Index - m.top
	space := width - gutter - 8 // seven columns separated by eight vertical lines
	for i, d := range m.days {
		w := space*(i+1)/7 - space*i/7
		selected := ""
		if i == column {
			selected = m.selected
		}
		lines[0] += " " + m.dayHeader(i, w)
		for r := 0; r < allDayRows; r++ {
			lines[1+r] += " " + allDayCell(d.allDay, r, w, selected)
		}
		cards := visibleCards(d.timed, m.top, rows)
		today := m.sunday.AddDate(0, 0, i).Equal(calendar.Midnight(m.now))
		for r, row := range axis {
			sep, fill, style := row.divider, row.fill, grid
			if i == 0 {
				sep = row.left
			}
			border := grid
			if today && nowRow == r && r < rows {
				sep, fill, style, border = "●", "─", red, red
			}
			if i == column && r == cursorRow {
				sep, fill, style, border = cursorPointer, cursorRule, cursorFrame, cursorFrame
			}
			lines[first+r] += border.Styled(sep) + timedCell(cards, m.top+r, w, selected, style, fill)
			if i == 6 {
				lines[first+r] += grid.Styled(row.right)
			}
		}
	}
	for i := 0; i < first; i++ {
		lines[i] += " "
	}
	return lines
}

// Clip after assigning lanes so overlapping events stay in their columns.
// Restart the label at the visible edge of a partially scrolled event.
func visibleCards(cards []eventCard, top, rows int) []eventCard {
	var visible []eventCard
	for _, card := range cards {
		if card.First.Index >= top+rows {
			break
		}
		if end := card.EndIndex(); end > top {
			card.First.Index = max(card.First.Index, top)
			card.Count = min(end, top+rows) - card.First.Index
			visible = append(visible, card)
		}
	}
	return visible
}

func allDayCell(events []eventCard, r, width int, selected string) string {
	if r >= len(events) {
		return strings.Repeat(" ", width)
	}
	b := events[r]
	extra := ""
	if r == allDayRows-1 && len(events) > allDayRows {
		for _, other := range events[r:] {
			if other.Key() == selected {
				b = other
			}
		}
		extra = fmt.Sprintf("+%d", len(events)-allDayRows)
		if width-len(extra) < 5 {
			extra = ""
		}
	}
	return blockLine(b, 0, 1, width-len(extra), b.Key() == selected, false) + muted.Styled(extra)
}

func timedCell(blocks []eventCard, r, width int, selected string, style ansi.Style, fill string) string {
	var active []eventCard
	for _, b := range blocks {
		if b.First.Index > r {
			break
		}
		if b.EndIndex() > r {
			active = append(active, b)
		}
	}
	if len(active) == 0 {
		return style.Styled(strings.Repeat(fill, width))
	}
	lanes := active[0].lanes
	if lanes == 1 || width/lanes < 5 {
		// Prefer the focused event when the column cannot fit all lanes.
		b := active[0]
		for _, a := range active {
			if a.Key() == selected {
				b = a
			}
		}
		return blockLine(b, r-b.First.Index, b.Count, width, b.Key() == selected, fill == cursorRule)
	}
	cells := make([]string, lanes)
	for i := range cells {
		w := width*(i+1)/lanes - width*i/lanes
		cells[i] = style.Styled(strings.Repeat(fill, w))
	}
	for _, b := range active {
		w := width*(b.lane+1)/lanes - width*b.lane/lanes
		cells[b.lane] = blockLine(b, r-b.First.Index, b.Count, w, b.Key() == selected, fill == cursorRule)
	}
	return strings.Join(cells, "")
}

// When a short event only has one text row, keep its title intact and
// use any spare space for the time.
func blockText(b eventCard, line, lines, width int) string {
	if line > 1 {
		return ""
	}
	if line == 1 {
		if width >= 11 {
			return b.Start.Format("15:04") + "–" + b.End.Format("15:04")
		}
		if width >= 5 {
			return b.Start.Format("15:04")
		}
		return ""
	}
	label := title(b.Event)
	if lines == 1 && !b.AllDay && ansi.StringWidth(label)+7 <= width {
		label += "  " + b.Start.Format("15:04")
	}
	return label
}

// Use a rounded frame when there's room for vertical padding. Shorter
// events use both rows for text or a single row with brackets.
func blockLine(b eventCard, line, height, width int, selected, rule bool) string {
	face, edge := ansi.NewStyle(), eventFrame
	if b.accountNumber > 0 {
		face = accountInk(b.accountNumber)
		edge = face
	}
	if selected {
		face, edge = face.Bold(), cursorFrame
	}
	gap := ""
	inner := width - 2
	if width >= 14 {
		inner -= 2
		gap = " "
		if rule {
			gap = cursorFrame.Styled(cursorRule)
		}
	}
	framed := height >= 3
	left, right := "│", "│"
	switch {
	case height == 1:
		left, right = "[", "]"
	case line == 0:
		left, right = "╭", "╮"
	case line == height-1:
		left, right = "╰", "╯"
	}
	if framed {
		if line == 0 || line == height-1 {
			if rule && selected {
				join := "┯"
				if line == height-1 {
					join = "┷"
				}
				return gap + edge.Styled(join+strings.Repeat(cursorRule, inner)+join) + gap
			}
			return gap + edge.Styled(left+strings.Repeat("─", inner)+right) + gap
		}
		line--
		height -= 2
	}
	pad := ""
	if inner >= 6 {
		pad = " "
	}
	if inner >= 17 {
		pad = "  "
	}
	content := inner - 2*len(pad)
	text := blockText(b, line, height, content)
	if rule && text == "" {
		return gap + edge.Styled("┿") + cursorFrame.Styled(strings.Repeat(cursorRule, inner)) + edge.Styled("┿") + gap
	}
	if rule {
		// If a title or time occupies the cursor row, run the line under it.
		face = slices.Concat(face, cursorUnderline)
		edge = slices.Concat(edge, cursorUnderline)
		if gap != "" {
			gap = cursorUnderline.Styled(" ")
		}
	}
	body := face.Styled(pad + fit(text, content) + pad)
	return gap + edge.Styled(left) + body + edge.Styled(right) + gap
}
