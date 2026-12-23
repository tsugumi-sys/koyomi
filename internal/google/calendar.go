package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

type Calendar struct {
	client   *http.Client
	endpoint string
}

// Only fields in changes are ever sent to Google. In particular, clearing
// the description needs an explicit empty string.
type changes struct {
	Title       string  `json:"summary"`
	Description string  `json:"description"`
	Start       instant `json:"start"`
	End         instant `json:"end"`
}

type instant struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
}

func (i instant) parse(loc *time.Location) (time.Time, error) {
	if i.Date != "" {
		return time.ParseInLocation(time.DateOnly, i.Date, loc)
	}
	t, err := time.Parse(time.RFC3339, i.DateTime)
	return t.In(loc), err
}

func (c *Calendar) Week(ctx context.Context, sunday time.Time) ([]calendar.Event, error) {
	end := sunday.AddDate(0, 0, 7)
	query := url.Values{
		"timeMin":      {sunday.Format(time.RFC3339)},
		"timeMax":      {end.Format(time.RFC3339)},
		"timeZone":     {sunday.Location().String()},
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		"fields":       {"nextPageToken,items(id,etag,status,summary,description,start,end)"},
	}
	var events []calendar.Event
	for {
		var page struct {
			NextPageToken string
			Items         []struct {
				ID, ETag, Status string
				changes
			}
		}
		err := c.request(ctx, http.MethodGet, c.endpoint+"?"+query.Encode(), "", nil, &page)
		if err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if item.Status == "cancelled" {
				continue
			}
			start, err := item.Start.parse(sunday.Location())
			if err != nil {
				return nil, fmt.Errorf("Invalid event start time: %w", err)
			}
			finish, err := item.End.parse(sunday.Location())
			if err != nil {
				return nil, fmt.Errorf("Invalid event end time: %w", err)
			}
			e := calendar.Event{
				ID: item.ID, ETag: item.ETag, Title: item.Title, Description: item.Description,
				Start: start, End: finish, AllDay: item.Start.Date != "",
			}
			if e.Overlaps(sunday, end) {
				events = append(events, e)
			}
		}
		if page.NextPageToken == "" {
			return events, nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
}

func eventBody(event calendar.Event) (io.Reader, error) {
	when := func(t time.Time) instant {
		if event.AllDay {
			return instant{Date: t.Format(time.DateOnly)}
		}
		return instant{DateTime: t.Format(time.RFC3339)}
	}
	data, err := json.Marshal(changes{
		Title: event.Title, Description: event.Description,
		Start: when(event.Start), End: when(event.End),
	})
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}

func (c *Calendar) Create(ctx context.Context, event calendar.Event) (calendar.Event, error) {
	body, err := eventBody(event)
	if err != nil {
		return calendar.Event{}, err
	}
	var result struct{ ID, ETag string }
	if err := c.request(ctx, http.MethodPost, c.endpoint+"?fields=id,etag", "", body, &result); err != nil {
		return calendar.Event{}, err
	}
	if result.ID == "" {
		return calendar.Event{}, errors.New("Google returned no event ID. Press r to refresh.")
	}
	event.ID, event.ETag = result.ID, result.ETag
	return event, nil
}

func (c *Calendar) Update(ctx context.Context, event calendar.Event) error {
	body, err := eventBody(event)
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPatch, c.endpoint+"/"+url.PathEscape(event.ID), event.ETag, body, nil)
}

func (c *Calendar) Delete(ctx context.Context, event calendar.Event) error {
	return c.request(ctx, http.MethodDelete, c.endpoint+"/"+url.PathEscape(event.ID), event.ETag, nil, nil)
}

func (c *Calendar) request(ctx context.Context, method, endpoint, etag string, body io.Reader, dst any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	if etag != "" {
		req.Header.Set("If-Match", etag)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		// The full list URL would push the actionable error off screen.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return fmt.Errorf("Google Calendar: %w", requestErr.Err)
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("Run 'koyomi auth google' to sign in again.")
	}
	if resp.StatusCode == http.StatusPreconditionFailed {
		return errors.New("Event changed elsewhere. Press r to refresh.")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var result struct{ Error struct{ Message string } }
		json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&result)
		return fmt.Errorf("Google Calendar %s %s", resp.Status, result.Error.Message)
	}
	if dst == nil {
		_, err := io.Copy(io.Discard, resp.Body)
		return err
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}
