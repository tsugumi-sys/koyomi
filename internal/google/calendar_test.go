package google

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tsugumi-sys/koyomi/internal/calendar"
)

func TestWeekPaginationAndLocalDates(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	sunday := calendar.Sunday(time.Date(2026, 3, 10, 13, 0, 0, 0, loc))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || q.Get("singleEvents") != "true" || q.Get("timeZone") != loc.String() ||
			q.Get("timeMin") != "2026-03-08T00:00:00-05:00" || q.Get("timeMax") != "2026-03-15T00:00:00-04:00" {
			t.Errorf("wrong list query: %v", q)
		}
		switch q.Get("pageToken") {
		case "":
			fmt.Fprint(w, `{"nextPageToken":"p 2","items":[
				{"id":"busy","etag":"etag1","summary":"会議","description":"メモ",
				 "start":{"dateTime":"2026-03-08T14:00:00Z"},"end":{"dateTime":"2026-03-08T15:00:00Z"}},
				{"status":"cancelled","id":"x"}]}`)
		case "p 2":
			fmt.Fprint(w, `{"items":[
				{"id":"day","start":{"date":"2026-03-07"},"end":{"date":"2026-03-09"}},
				{"id":"next","start":{"date":"2026-03-15"},"end":{"date":"2026-03-16"}}]}`)
		default:
			t.Errorf("unexpected page %v", q)
		}
	}))
	defer server.Close()
	c := Calendar{server.Client(), server.URL}
	events, err := c.Week(t.Context(), sunday)
	if err != nil || len(events) != 2 {
		t.Fatalf("events %+v, %v", events, err)
	}
	first := events[0]
	if first.ID != "busy" || first.ETag != "etag1" || first.Title != "会議" || first.Description != "メモ" || first.Start.Hour() != 10 || first.Start.Location() != loc || first.AllDay {
		t.Errorf("time or metadata: %+v", first)
	}
	if !events[1].AllDay || !events[1].End.Equal(sunday.AddDate(0, 0, 1)) {
		t.Errorf("all day: %+v", events[1])
	}
}

func TestCreateEvent(t *testing.T) {
	start := time.Date(2026, 12, 23, 23, 0, 0, 0, time.FixedZone("JST", 9*3600))
	draft := calendar.Event{Title: "打ち合わせ", Description: "メモ", Start: start, End: start.Add(time.Hour)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/events" || r.Header.Get("If-Match") != "" ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected insert: %s %s %v", r.Method, r.URL, r.Header)
		}
		var body changes
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Title != draft.Title || body.Description != draft.Description ||
			body.Start != (instant{DateTime: "2026-12-23T23:00:00+09:00"}) ||
			body.End != (instant{DateTime: "2026-12-24T00:00:00+09:00"}) {
			t.Errorf("insert body: %+v", body)
		}
		fmt.Fprint(w, `{"id":"new","etag":"v1"}`)
	}))
	defer server.Close()
	c := Calendar{server.Client(), server.URL + "/events"}
	got, err := c.Create(t.Context(), draft)
	want := draft
	want.ID, want.ETag = "new", "v1"
	if err != nil || got != want {
		t.Fatalf("create: %+v, %v", got, err)
	}
}

func TestConditionalChanges(t *testing.T) {
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	e := calendar.Event{ID: "single_instance", ETag: `"version1"`, Start: start, End: start.AddDate(0, 0, 1), Title: "edited"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/single_instance" || r.Header.Get("If-Match") != e.ETag {
			t.Errorf("request: %v", r)
		}
		switch r.Method {
		case "PATCH":
			var fields map[string]any
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
				t.Error(err)
				return
			}
			if len(fields) != 4 || fields["summary"] != "edited" || fields["description"] != "" {
				t.Errorf("patch fields: %v", fields)
			}
			when := fields["start"].(map[string]any)
			if len(when) != 1 || (when["date"] != "2026-01-05" && when["dateTime"] != "2026-01-05T00:00:00Z") {
				t.Errorf("start: %v", when)
			}
			w.WriteHeader(http.StatusOK)
		case "DELETE":
			w.WriteHeader(http.StatusPreconditionFailed)
		default:
			t.Errorf("method %s", r.Method)
		}
	}))
	defer server.Close()
	c := Calendar{server.Client(), server.URL}
	if err := c.Update(t.Context(), e); err != nil {
		t.Fatal(err)
	}
	allDay := e
	allDay.AllDay = true
	if err := c.Update(t.Context(), allDay); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(t.Context(), e); err == nil || !strings.Contains(err.Error(), "Press r to refresh") {
		t.Errorf("conflict: %v", err)
	}
}
