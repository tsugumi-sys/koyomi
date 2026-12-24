# koyomi

koyomi is a small, minimalist terminal calendar with Vim-style keybindings.

![On-screen keys show how to switch weeks in koyomi, edit and add events in Helix, and search for “print”](demo/kym.gif)

## How to Use

Install koyomi with Homebrew on macOS or Linux.

```sh
brew install tsugumi-sys/tap/koyomi
```

If you installed v0.1.0, run `brew upgrade tsugumi-sys/tap/koyomi`. Starting with v0.2.0, the command is `kym`. Your existing Google sign-in still works.

Before your first launch, [connect Google Calendar](docs/providers/google.md). Run `kym` to open your calendar.

```sh
kym
kym --timezone America/New_York
```

If you [build koyomi locally](docs/developers.md), use `./kym` in place of `kym`.

To [connect multiple Google accounts](docs/providers/google.md#multiple-accounts), run `kym auth google` once per account and choose the account in your browser. Start `kym` to see their primary calendars together. Each account has a color, and the selected event shows its account in the status line. Use `Tab` to cycle through overlapping events, including separate copies of the same meeting.

The default time zone for viewing and editing events is `Asia/Tokyo`. Use `--timezone` to choose another time zone.

koyomi fetches the current week at startup and refreshes the displayed week every 10 seconds. It also fetches events immediately when you change weeks, save an event, or delete one.

## Keyboard shortcuts

| Key | Action |
| --- | --- |
| `h` / `l` or `←` / `→` | Move to the previous or next day at the same hour. |
| `j` / `k` or `↓` / `↑` | In the week view, step through timed events in the current hour, then move down or up one hour. |
| `Tab` | Cycle through events at the cursor, including all-day events. |
| `t` | Return to today in the week view. |
| `Space` then `f` | Search the displayed week by title, description, date, time or account email. |
| `Enter` | Open the selected event from the week view or search results. |
| `i` | Start a one-hour draft at the cursor, even if the hour is occupied. With multiple accounts, choose a calendar with `j` / `k` and press `Enter` to open the editor. |
| `e` | Edit the event from its details view. |
| `d` twice | Delete the event from Google Calendar while viewing its details. |
| `Esc` | Return to the week view from search, event details or the calendar picker. |
| `q` | Quit from the week view or event details. |

Search results list ongoing events first, followed by upcoming events and then past events. Each group is sorted by start time. Edits and deletions go to the account shown in the event details. For recurring events, they apply only to the selected occurrence.

## Create and edit events

### Editor settings

koyomi checks `VISUAL`, then `EDITOR`, and falls back to `vi`.

For graphical editors, use a command that waits for the file to close. For example, to use VS Code, run `VISUAL="code --wait" kym`.

### Event fields

Pressing `i` opens a timed event in Markdown. The all-day column below applies when editing an existing all-day event.

```md
---
date: 2026/01/05
from: 6:30am
to: 5:50pm
title: Planning meeting
---
Review the agenda for the day.
```

| Field | Timed events | All-day events | How to fill it in |
| --- | --- | --- | --- |
| `date` | Required | Required | Start date in `YYYY/MM/DD` or `MM/DD/YYYY` format. |
| `end_date` | Required if the event crosses midnight | Required for multi-day events | Otherwise optional. Use the same format as `date`. For all-day events, enter the last day included. |
| `from` | Required | Omit | Start time in 12-hour (`6:30am`) or 24-hour (`06:30`) format. |
| `to` | Required | Omit | End time in either format. The event must end after it starts. |
| `title` | Required | Required | Event name on one line. |
| Description | Optional | Optional | Write the description below the closing `---`. It can span multiple lines. |

koyomi rounds edited times to the nearest 15 minutes, so `5:50pm` becomes `17:45`.

For an event from 22:00 on January 5 to 02:00 the next morning, use `date: 2026/01/05`, `from: 22:00`, `end_date: 2026/01/06`, and `to: 02:00`. If you press `i` at `23:00`, koyomi sets `end_date` to the next day and `to` to `00:00` automatically.

Save and close the file to update Google Calendar and return to the week view. Close the file without changes to cancel. If validation fails, koyomi adds a comment beginning with `# koyomi:` at the end of the header and reopens the file for corrections.
