# koyomi

koyomi is a terminal calendar for your primary Google Calendar. It shows one week at a time, from Sunday through Saturday. You can search the week, edit existing events in your preferred text editor, and delete events.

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

koyomi fetches the current week at startup and refreshes the displayed week every 10 seconds. It also fetches events immediately when you change weeks, save an edit, or delete an event.

## Edit events

koyomi uses `VISUAL`, then `EDITOR`, and falls back to `vi`. For a graphical editor, use an option that waits for the file to close, such as `VISUAL="code --wait" ./koyomi`.

The editor opens a Markdown file with the date, time, and title in the header and the event description below it.

```md
---
date: 2026/01/05
from: 6:30am
to: 5:50pm
title: Planning meeting
---
Review the agenda for the day.
```

- Dates accept `YYYY/MM/DD` or `MM/DD/YYYY`.
- Times accept either a 12-hour clock with `am` or `pm`, or a 24-hour clock. koyomi rounds edited times to the nearest 15 minutes, so `5:50pm` becomes `17:45`.
- For events that cross midnight, add an end date such as `end_date: 2026/01/06`.
- All-day events omit `from` and `to`. For a multi-day all-day event, set `end_date` to the last day the event includes.

Save and close the file to update Google Calendar and return to the week view. Close the file without changes to cancel. If validation fails, koyomi adds a comment beginning with `# koyomi:` at the end of the header and reopens the file for corrections.
