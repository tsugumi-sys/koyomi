package calendar

import (
	"testing"
	"time"
)

func TestHourCursor(t *testing.T) {
	now := time.Date(2026, 12, 26, 10, 59, 0, 0, time.UTC)
	cursor := CursorAt(now)
	if BlockAt(now).Index != 43 || cursor.Blocks().First.Index != 40 || cursor.Blocks().Count != 4 {
		t.Fatalf("10:59 should be the last quarter of the 10:00 hour: %+v", cursor)
	}
	if cursor.MoveHours(1).Blocks().First.Index != 44 || cursor.MoveHours(-20).Hour != 0 || cursor.MoveHours(20).Hour != 23 {
		t.Fatal("hour navigation must stay on the same day")
	}
	tomorrow := cursor.MoveDays(1)
	if tomorrow.Hour != 10 || tomorrow.Day.Weekday() != time.Sunday || tomorrow.Blocks().Overlaps(cursor.Blocks()) {
		t.Fatal("the same hour on two different dates must not overlap")
	}
}

func TestNewEventAtCursor(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	cursor := CursorAt(time.Date(2026, 3, 8, 17, 45, 0, 0, loc))
	draft, ok := cursor.NewEvent()
	start := time.Date(2026, 3, 8, 17, 0, 0, 0, loc)
	if !ok || draft != (Event{Start: start, End: start.Add(time.Hour)}) {
		t.Fatalf("unexpected draft on a DST transition day: %+v", draft)
	}
	if _, ok := cursor.MoveHours(-15).NewEvent(); ok {
		t.Fatal("created an event at the skipped 02:00 hour")
	}
}

func TestEventBlockBoundaries(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.FixedZone("JST", 9*3600))
	hour := CursorAt(day.Add(10 * time.Hour)).Blocks()
	for _, test := range []struct {
		from, to     string
		first, count int
		overlap      bool
	}{
		{"09:30", "10:00", 38, 2, false},
		{"09:45", "10:01", 39, 2, true},
		{"10:00", "10:15", 40, 1, true},
		{"10:59", "11:00", 43, 1, true},
		{"11:00", "11:30", 44, 2, false},
		{"01:00", "23:45", 4, 91, true},
	} {
		at := func(clock string) time.Time {
			value, err := time.ParseInLocation("2006-01-02 15:04", "2026-12-23 "+clock, day.Location())
			if err != nil {
				t.Fatal(err)
			}
			return value.UTC()
		}
		event := Event{Start: at(test.from), End: at(test.to)}
		span, ok := event.BlocksOn(day)
		if !ok || span.First.Index != test.first || span.Count != test.count || span.Overlaps(hour) != test.overlap {
			t.Errorf("%s to %s: %+v, overlap %v", test.from, test.to, span, span.Overlaps(hour))
		}
	}
}

func TestOvernightBlocks(t *testing.T) {
	midnight := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	e := Event{Start: midnight.Add(-15 * time.Minute), End: midnight.Add(30 * time.Minute)}
	before, ok1 := e.BlocksOn(e.Start)
	after, ok2 := e.BlocksOn(e.End)
	if !ok1 || !ok2 || before.First.Index != 95 || before.EndIndex() != 96 || after.First.Index != 0 || after.EndIndex() != 2 || before.Overlaps(after) {
		t.Fatalf("overnight event: %+v %+v", before, after)
	}
	e.End = midnight
	if _, ok := e.BlocksOn(midnight); ok {
		t.Fatal("an event ending at midnight leaked into the next day")
	}
}
