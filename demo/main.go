// Command demo runs the regular koyomi UI with a fresh, in-memory calendar.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
	"github.com/tsugumi-sys/koyomi/internal/tui"
)

// Start with a single refresh. The normal Init also starts a wall-clock
// timer, which would replace the simulated time after ten seconds.
type recording struct{ *tui.Model }

func (m recording) Init() tea.Cmd {
	_, refresh := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	return refresh
}

func main() {
	zone, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	now := time.Date(2026, time.December, 12, 10, 0, 0, 0, zone)
	model := tui.New(context.Background(), newCalendar(zone), now)
	if _, err := tea.NewProgram(recording{model}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type memoryCalendar struct {
	mu     sync.Mutex
	next   int
	events []calendar.Event
}

func (c *memoryCalendar) Week(_ context.Context, sunday time.Time) ([]calendar.Event, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	end := sunday.AddDate(0, 0, 7)
	var week []calendar.Event
	for _, e := range c.events {
		if e.Overlaps(sunday, end) {
			week = append(week, e)
		}
	}
	return week, nil
}

func (c *memoryCalendar) Create(_ context.Context, e calendar.Event) (calendar.Event, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	e.ID = strconv.Itoa(c.next)
	c.events = append(c.events, e)
	return e, nil
}

func (c *memoryCalendar) Update(_ context.Context, e calendar.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.events {
		if c.events[i].ID == e.ID {
			c.events[i] = e
			return nil
		}
	}
	return errors.New("event not found")
}

func (c *memoryCalendar) Delete(_ context.Context, e calendar.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = slices.DeleteFunc(c.events, func(v calendar.Event) bool { return v.ID == e.ID })
	return nil
}
