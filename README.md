# koyomi

koyomi is a terminal calendar for your primary Google Calendar. It shows one week at a time, from Sunday through Saturday. You can search the week, create and edit events in your preferred text editor, and delete events.

Search results list ongoing events first, followed by upcoming events and then past events. Each group is sorted by start time. For recurring events, edits and deletions apply only to the selected occurrence.

See the [developer guide](docs/developers.md) to build and test koyomi locally.

## Connect Google Calendar

**We recommend [Personal mode](https://support.google.com/cloud/answer/15544987) for individual use.** Only the Google account that created the app can authorize it. Personal mode requires no OAuth app verification and avoids the seven-day authorization limit that applies to Calendar access in Testing.

1. Sign in with the Google account you use for your calendar and open [Personal mode setup](https://console.cloud.google.com/auth/overview/personal). Create a project or select an existing Personal mode project. Google does not support converting an External or Internal project to Personal mode.
2. Choose **Desktop app** and create an OAuth client. Select **Download JSON** before closing the dialog.
3. Enable the [Google Calendar API](https://console.cloud.google.com/flows/enableapi?apiid=calendar-json.googleapis.com) in the same project.

Set `KOYOMI_GOOGLE_CREDENTIALS` to the path of the downloaded JSON file. Replace the example path with your own.

```sh
KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/credentials.json" ./koyomi auth google
```

If the environment variable is already set, run `./koyomi auth google`. When switching OAuth clients, point the variable to the new file and authenticate again.

koyomi opens Google's sign-in page in your default browser. Grant access within five minutes. If the browser fails to launch, open the URL printed in the terminal on the same machine.

### Credentials and permissions

koyomi requests the [`calendar.events.owned` scope](https://developers.google.com/workspace/calendar/api/auth) and reads and writes events on your primary calendar only. No application configuration file is required.

koyomi saves the OAuth client credentials and tokens in a plain-text file with owner-only permissions (`0600`). Keep both this file and the downloaded JSON private and out of version control.

| Platform | Default session file |
| --- | --- |
| macOS | `~/Library/Application Support/koyomi/google.json` |
| Linux | `~/.config/koyomi/google.json` |

## Run

After signing in, run `./koyomi`. The default time zone for viewing and editing events is `Asia/Tokyo`. Use `--timezone` to choose another time zone.

```sh
./koyomi
./koyomi --timezone America/New_York
```

koyomi fetches the current week at startup and refreshes the displayed week every 10 seconds. It also fetches events immediately when you change weeks, save an event, or delete one.

### Keyboard shortcuts

| Key | Action |
| --- | --- |
| `h` / `l` or `←` / `→` | Move to the previous or next day at the same hour. |
| `j` / `k` or `↓` / `↑` | In the week view, step through timed events in the current hour, then move down or up one hour. |
| `Tab` | Cycle through events at the cursor, including all-day events. |
| `t` | Return to today in the week view. |
| `Space` then `f` | Search the displayed week. |
| `Enter` | Open the selected event from the week view or search results. |
| `i` | In the week view, open your editor with a one-hour draft at the cursor, even if the hour is occupied. |
| `e` | Edit the event from its details view. |
| `d` twice | Delete the event from Google Calendar while viewing its details. |
| `Esc` | Return to the week view from search or event details. |
| `q` | Quit from the week view or event details. |

## Create and edit events

| Editor setting | How it works |
| --- | --- |
| Selection order | koyomi checks `VISUAL`, then `EDITOR`, and falls back to `vi`. |
| Graphical editors | Use a command that waits for the file to close, such as `VISUAL="code --wait" ./koyomi`. |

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
