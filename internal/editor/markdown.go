// Package editor handles the editable Markdown representation of an event.
package editor

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

const (
	dateLayout  = "2006/01/02"
	clockLayout = "15:04"
	errorPrefix = "# koyomi: "
)

func format(e calendar.Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\ndate: %s\n", e.Start.Format(dateLayout))
	end := e.End
	if e.AllDay {
		// Show the last included day in the editor.
		end = end.AddDate(0, 0, -1)
	}
	if end.Format(dateLayout) != e.Start.Format(dateLayout) {
		fmt.Fprintf(&b, "end_date: %s\n", end.Format(dateLayout))
	}
	if !e.AllDay {
		fmt.Fprintf(&b, "from: %s\nto: %s\n", e.Start.Format(clockLayout), e.End.Format(clockLayout))
	}
	fmt.Fprintf(&b, "title: %s\n---\n%s\n", strings.ReplaceAll(e.Title, "\n", " "), e.Description)
	return b.String()
}

func parseDate(s string, loc *time.Location) (time.Time, error) {
	for _, layout := range []string{"2006/1/2", "1/2/2006"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("Use YYYY/MM/DD or MM/DD/YYYY.")
}

func parseClock(day time.Time, s string) (time.Time, error) {
	s = strings.ToLower(s)
	layout := clockLayout
	if strings.HasSuffix(s, "am") || strings.HasSuffix(s, "pm") {
		s = strings.TrimSpace(s[:len(s)-2]) + s[len(s)-2:]
		layout = "3:04pm"
	}
	clock, err := time.Parse(layout, s)
	hour, _, _ := strings.Cut(s, ":")
	if err != nil || (layout == "3:04pm" && (hour == "0" || hour == "00")) {
		return time.Time{}, errors.New("Enter a time such as 6:30am or 18:30.")
	}
	minutes := (clock.Hour()*60 + clock.Minute() + 7) / 15 * 15
	if minutes == 24*60 {
		return day.AddDate(0, 0, 1), nil
	}
	t := time.Date(day.Year(), day.Month(), day.Day(), minutes/60, minutes%60, 0, 0, day.Location())
	if t.Hour()*60+t.Minute() != minutes {
		return time.Time{}, errors.New("This time does not exist in the selected time zone.")
	}
	return t, nil
}

func metadata(text string) (map[string]string, string, error) {
	fields := make(map[string]string)
	lines := strings.Split(text, "\n")
	if lines[0] != "---" {
		return nil, "", errors.New("Start the file with --- on its own line.")
	}
	for i, line := range lines[1:] {
		if line == "---" {
			body := strings.Join(lines[i+2:], "\n")
			return fields, strings.TrimSuffix(body, "\n"), nil
		}
		if strings.HasPrefix(line, errorPrefix) || strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if !ok {
			return nil, "", fmt.Errorf("Use the 'key: value' format on line %d.", i+2)
		}
		switch key {
		case "date", "end_date", "from", "to", "title":
		default:
			return nil, "", fmt.Errorf("Unknown field on line %d.", i+2)
		}
		if _, exists := fields[key]; exists {
			return nil, "", fmt.Errorf("Duplicate field %q on line %d.", key, i+2)
		}
		fields[key] = strings.TrimSpace(value)
	}
	return nil, "", errors.New("End the header with --- on its own line.")
}

func parse(text string, original calendar.Event) (calendar.Event, error) {
	fields, description, err := metadata(text)
	if err != nil {
		return calendar.Event{}, err
	}
	title, ok := fields["title"]
	if !ok || (title == "" && original.Title != "") {
		return calendar.Event{}, errors.New("Enter a title.")
	}
	loc := original.Start.Location()
	start, err := parseDate(fields["date"], loc)
	if err != nil {
		return calendar.Event{}, fmt.Errorf("date: %w", err)
	}
	end := start
	if value, ok := fields["end_date"]; ok {
		end, err = parseDate(value, loc)
		if err != nil {
			return calendar.Event{}, fmt.Errorf("end_date: %w", err)
		}
	}
	if original.AllDay {
		_, from := fields["from"]
		_, to := fields["to"]
		if from || to {
			return calendar.Event{}, errors.New("Remove 'from' and 'to' for an all-day event.")
		}
		end = end.AddDate(0, 0, 1)
	} else {
		// Editing only the text must not reschedule an imported event with
		// off-grid times or an ambiguous clock time during a DST transition.
		editedClock := func(day time.Time, value string, before time.Time) (time.Time, error) {
			if day.Equal(calendar.Midnight(before)) && value == before.Format(clockLayout) {
				return before, nil
			}
			return parseClock(day, value)
		}
		start, err = editedClock(start, fields["from"], original.Start)
		if err != nil {
			return calendar.Event{}, fmt.Errorf("from: %w", err)
		}
		end, err = editedClock(end, fields["to"], original.End)
		if err != nil {
			return calendar.Event{}, fmt.Errorf("to: %w", err)
		}
	}
	if !end.After(start) {
		return calendar.Event{}, errors.New("The end must be after the start. Set end_date if the event crosses midnight.")
	}
	e := original
	e.Start, e.End, e.Title, e.Description = start, end, title, description
	return e, nil
}

// Keep the diagnostic inside the header, even when the user broke a delimiter.
func annotate(text string, problem error) string {
	message := errorPrefix + problem.Error()
	lines := strings.Split(text, "\n")
	var result []string
	for i, line := range lines {
		if i > 0 && line == "---" {
			result = append(result, message)
			result = append(result, lines[i:]...)
			return strings.Join(result, "\n")
		}
		if !strings.HasPrefix(line, errorPrefix) {
			result = append(result, line)
		}
	}
	return strings.Join(result, "\n") + "\n" + message + "\n"
}
