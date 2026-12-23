package calendar

import "time"

const (
	BlocksPerHour = 4
	BlocksPerDay  = 24 * BlocksPerHour
)

// Block identifies one quarter-hour on a local calendar date. Indices use
// wall-clock time so each column has the same grid even on DST transitions.
type Block struct {
	Day   time.Time
	Index int
}

func BlockAt(t time.Time) Block {
	return Block{Day: Midnight(t), Index: t.Hour()*BlocksPerHour + t.Minute()/15}
}

// A BlockRange covers consecutive blocks on a single day.
type BlockRange struct {
	First Block
	Count int
}

func (r BlockRange) EndIndex() int { return r.First.Index + r.Count }

func (r BlockRange) Overlaps(other BlockRange) bool {
	return r.Count > 0 && other.Count > 0 && r.First.Day.Equal(other.First.Day) &&
		r.First.Index < other.EndIndex() && other.First.Index < r.EndIndex()
}

// BlocksOn clips an event to the date and includes every touched quarter.
// An event ending on a boundary does not occupy the next block.
func (e Event) BlocksOn(date time.Time) (BlockRange, bool) {
	day := Midnight(date)
	next := day.AddDate(0, 0, 1)
	if !e.Start.Before(e.End) || !e.Overlaps(day, next) {
		return BlockRange{}, false
	}
	first := Block{Day: day}
	end := BlocksPerDay
	if !e.AllDay && e.Start.After(day) {
		first = BlockAt(e.Start.In(day.Location()))
	}
	if !e.AllDay && e.End.Before(next) {
		end = BlockAt(e.End.Add(-time.Nanosecond).In(day.Location())).Index + 1
	}
	return BlockRange{First: first, Count: max(1, end-first.Index)}, true
}

// Cursor selects one clock hour, independently of any events on that date.
type Cursor struct {
	Day  time.Time
	Hour int
}

func CursorAt(t time.Time) Cursor { return Cursor{Day: Midnight(t), Hour: t.Hour()} }

func (c Cursor) Blocks() BlockRange {
	return BlockRange{First: Block{Day: c.Day, Index: c.Hour * BlocksPerHour}, Count: BlocksPerHour}
}

// NewEvent starts a one-hour draft at the cursor. A daylight saving
// transition can skip the selected wall-clock hour.
func (c Cursor) NewEvent() (Event, bool) {
	y, m, d := c.Day.Date()
	start := time.Date(y, m, d, c.Hour, 0, 0, 0, c.Day.Location())
	if start.Hour() != c.Hour || start.Minute() != 0 || start.Day() != d {
		return Event{}, false
	}
	return Event{Start: start, End: start.Add(time.Hour)}, true
}

func (c Cursor) MoveDays(days int) Cursor {
	c.Day = c.Day.AddDate(0, 0, days)
	return c
}

func (c Cursor) MoveHours(hours int) Cursor {
	c.Hour = min(23, max(0, c.Hour+hours))
	return c
}
