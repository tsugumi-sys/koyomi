package tui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

const (
	slotsPerHour = calendar.BlocksPerHour
	slots        = calendar.BlocksPerDay
)

// A card adds week-view lane information to the part of an event on one date.
type eventCard struct {
	calendar.Event
	calendar.BlockRange
	lane, lanes   int
	accountNumber int
}

type day struct {
	allDay, timed []eventCard
}

func layout(sunday time.Time, events []calendar.Event, accounts ...calendar.Account) [7]day {
	numbers := make(map[string]int)
	if len(accounts) > 1 {
		for i, account := range accounts {
			numbers[account.ID] = i + 1
		}
	}
	var days [7]day
	for i := range days {
		date := sunday.AddDate(0, 0, i)
		d := &days[i]
		for _, e := range events {
			span, ok := e.BlocksOn(date)
			if !ok {
				continue
			}
			card := eventCard{Event: e, BlockRange: span, accountNumber: numbers[e.Account]}
			if e.AllDay {
				d.allDay = append(d.allDay, card)
			} else {
				d.timed = append(d.timed, card)
			}
		}
		slices.SortFunc(d.timed, func(a, b eventCard) int {
			return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.accountNumber, b.accountNumber), strings.Compare(a.ID, b.ID))
		})
		assignLanes(d.timed)
	}
	return days
}

func assignLanes(blocks []eventCard) {
	for len(blocks) > 0 {
		var ends []int
		n, end := 0, blocks[0].EndIndex()
		for n < len(blocks) && blocks[n].First.Index < end {
			b := &blocks[n]
			lane := slices.IndexFunc(ends, func(last int) bool { return last <= b.First.Index })
			if lane < 0 {
				lane = len(ends)
				ends = append(ends, b.EndIndex())
			}
			ends[lane] = b.EndIndex()
			b.lane = lane
			end = max(end, b.EndIndex())
			n++
		}
		for i := range blocks[:n] {
			blocks[i].lanes = len(ends)
		}
		blocks = blocks[n:]
	}
}

// Pinned all-day events don't add a navigation stop to every hour.
func (d day) timedAt(cursor calendar.Cursor) []eventCard {
	hour := cursor.Blocks()
	var matches []eventCard
	for _, card := range d.timed {
		if card.First.Index >= hour.EndIndex() {
			break
		}
		if hour.Overlaps(card.BlockRange) {
			matches = append(matches, card)
		}
	}
	return matches
}

func (m *Model) matches() []calendar.Event {
	var results []calendar.Event
	terms := strings.Fields(strings.ToLower(m.query))
	for _, e := range m.events {
		content := strings.ToLower(e.Title + " " + e.Description + " " + when(e) + " " + m.accountName(e))
		if !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(content, term) }) {
			results = append(results, e)
		}
	}
	rank := func(e calendar.Event) int {
		if !e.End.After(m.now) {
			return 2
		}
		if e.Start.After(m.now) {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(results, func(a, b calendar.Event) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), a.Start.Compare(b.Start))
	})
	return results
}
