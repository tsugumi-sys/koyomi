# Connect Google Calendar

For one account, we recommend [Personal mode](https://support.google.com/cloud/answer/15544987). Only the Google account that created the app can authorize it. Personal mode requires no OAuth app verification and avoids the seven-day authorization limit that applies to Calendar access in Testing. If you already have a Desktop OAuth client that both accounts can use, skip to [Multiple accounts](#multiple-accounts).

1. Sign in with the Google account you use for your calendar and open [Personal mode setup](https://console.cloud.google.com/auth/overview/personal). Create a project or select an existing Personal mode project. Google does not support converting an External or Internal project to Personal mode.
2. Choose **Desktop app** and create an OAuth client. Select **Download JSON** before closing the dialog.
3. Enable the [Google Calendar API](https://console.cloud.google.com/flows/enableapi?apiid=calendar-json.googleapis.com) in the same project.

Set `KOYOMI_GOOGLE_CREDENTIALS` to the path of the downloaded JSON file. Replace the example path with your own. For a local build, use `./kym` in place of `kym` in these commands.

```sh
KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/credentials.json" kym auth google
```

If the environment variable is already set, run `kym auth google`. When switching OAuth clients, point the variable to the new file and authenticate again.

koyomi opens Google's sign-in page in your default browser. Grant access within five minutes. If the browser fails to launch, open the URL printed in the terminal on the same machine.

Once you sign in, run `kym` to open your week.

## Multiple accounts

Run `kym auth google` for each account. Choose a different account in the browser each time. Start `kym` after signing in to see all primary calendars in one week.

If both accounts can use the same OAuth client, set `KOYOMI_GOOGLE_CREDENTIALS` once and reuse it. Check the project's [OAuth audience](https://support.google.com/cloud/answer/15544987) and enable the [Google Calendar API](https://console.cloud.google.com/flows/enableapi?apiid=calendar-json.googleapis.com). A Google Workspace administrator may need to approve access.

```sh
export KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/credentials.json"
kym auth google
kym auth google
kym
```

With separate clients, including Personal mode projects, use the corresponding JSON file for each sign-in.

```sh
KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/home.json" kym auth google
KOYOMI_GOOGLE_CREDENTIALS="$HOME/Downloads/work.json" kym auth google
kym
```

The environment variable is used only during sign-in. Signing in again updates the saved credentials for that Google account, even if its email address or OAuth client has changed. Restart any open `kym` windows to load the new sessions.

### Upgrading from an earlier version

Your existing login still works. Older versions saved no account ID or email, so the calendar appears as **Previous account**. To give it an email label or switch its OAuth client, sign in to that account again and answer `y` when asked if it matches the previous login. If you are adding a different account, press `Enter` to keep both.

## Manage saved accounts

Run `kym auth list` to see the calendar provider and email address for each account saved on this device. This works offline without setting `KOYOMI_GOOGLE_CREDENTIALS`.

```text
Google Calendar  you@example.com
Google Calendar  work@example.com
```

Close any open `kym` windows. To disconnect one account, replace the example address with the address from the list.

```sh
kym auth remove you@example.com
```

The command immediately deletes the matching local sign-in. It ignores letter case and refuses to remove anything if the address matches multiple accounts.

Your calendar events and Google's access permissions stay unchanged. To reconnect, run `kym auth google` again. To revoke access at Google, open [your Google account connections](https://myaccount.google.com/connections) for the account you disconnected.

## Credentials and permissions

koyomi requests [`openid` and `email`](https://developers.google.com/identity/openid-connect/openid-connect) to identify each account by the verified Google ID token's `sub` claim and display its email address. It uses [`calendar.events.owned`](https://developers.google.com/workspace/calendar/api/auth) to read and write events on each account's primary calendar. No application configuration file is required.

koyomi saves each account's email address, Google ID, OAuth client credentials and tokens in a separate plain-text file with owner-only permissions (`0600`). Keep these files and the downloaded JSON private and out of version control.

| Platform | Default session directory |
| --- | --- |
| macOS | `~/Library/Application Support/koyomi/google/` |
| Linux | `~/.config/koyomi/google/` |

The original login stays in `google.json` alongside the `google/` directory.
