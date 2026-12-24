# Connect Google Calendar

**We recommend [Personal mode](https://support.google.com/cloud/answer/15544987) for individual use.** Only the Google account that created the app can authorize it. Personal mode requires no OAuth app verification and avoids the seven-day authorization limit that applies to Calendar access in Testing.

1. Sign in with the Google account you use for your calendar and open [Personal mode setup](https://console.cloud.google.com/auth/overview/personal). Create a project or select an existing Personal mode project. Google does not support converting an External or Internal project to Personal mode.
2. Choose **Desktop app** and create an OAuth client. Select **Download JSON** before closing the dialog.
3. Enable the [Google Calendar API](https://console.cloud.google.com/flows/enableapi?apiid=calendar-json.googleapis.com) in the same project.

Set `KOYOMI_GOOGLE_CREDENTIALS` to the path of the downloaded JSON file. Replace the example path with your own. For a local build, use `./koyomi` in place of `koyomi` in these commands.

```sh
KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/credentials.json" koyomi auth google
```

If the environment variable is already set, run `koyomi auth google`. When switching OAuth clients, point the variable to the new file and authenticate again.

koyomi opens Google's sign-in page in your default browser. Grant access within five minutes. If the browser fails to launch, open the URL printed in the terminal on the same machine.

Once you sign in, [start koyomi](../../README.md#how-to-use).

## Credentials and permissions

koyomi requests the [`calendar.events.owned` scope](https://developers.google.com/workspace/calendar/api/auth) and reads and writes events on your primary calendar only. No application configuration file is required.

koyomi saves the OAuth client credentials and tokens in a plain-text file with owner-only permissions (`0600`). Keep both this file and the downloaded JSON private and out of version control.

| Platform | Default session file |
| --- | --- |
| macOS | `~/Library/Application Support/koyomi/google.json` |
| Linux | `~/.config/koyomi/google.json` |
