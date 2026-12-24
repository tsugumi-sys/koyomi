// Package calendar defines the provider-independent weekly calendar.
package calendar

import (
	"context"
	"time"
)

// End is exclusive, including for all-day events. Both times are in the
// requested display zone. Account, ID and ETag are opaque to the editor.
type Event struct {
	Account, ID, ETag  string
	Start, End         time.Time
	AllDay             bool
	Title, Description string
}

// Key identifies an event across accounts without changing the provider's ID.
// Account IDs cannot contain a slash. An unnamed provider is always used alone.
func (e Event) Key() string {
	if e.Account == "" {
		return e.ID
	}
	return e.Account + "/" + e.ID
}

// Account represents one sign-in. Err records a session that could not be
// opened, so other accounts can still be displayed.
type Account struct {
	ID       string
	Name     string
	Provider Provider
	Err      error
}

type Provider interface {
	Week(ctx context.Context, sunday time.Time) ([]Event, error)
	Create(ctx context.Context, event Event) (Event, error)
	Update(ctx context.Context, event Event) error
	Delete(ctx context.Context, event Event) error
}

func Midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func Sunday(t time.Time) time.Time {
	return Midnight(t).AddDate(0, 0, -int(t.Weekday()))
}

func (e Event) Overlaps(start, end time.Time) bool {
	return e.Start.Before(end) && e.End.After(start)
}
