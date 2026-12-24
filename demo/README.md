# Record a koyomi demo

The [project README](../README.md) shows [a demo recorded with asciinema](kym.gif) using Helix and on-screen keystrokes.

## Record the Vim version with VHS

Run these commands from the repository root with Go 1.26+, VHS 2, FFmpeg and Vim installed.

```sh
mkdir -p dist
vhs demo/kym.tape
```

The tape writes `dist/kym-demo.mp4` and `dist/kym-demo.gif` at 1920 × 1080.

The demo starts on Saturday, December 12, 2026 at 10:00 JST. The regular week view, event editor and search run against 40 fictional events for December 6–19. Each launch starts fresh. No Google credentials or calendar access are needed.

## Rehearse by hand

```sh
VISUAL="vim -Nu demo/vimrc -i NONE -n" go run -buildvcs=false ./demo
```

Use this command for rehearsals. The installed `kym` still opens your real calendar.

1. Press `l` three times to cross into the next week and select **Photo Review** on Tuesday. Press `Enter` to read the notes.
2. Press `e` and change the title to **Print Review**. Save with `Esc`, `:wq`, `Enter`.
3. Press `ljjj` to move to Wednesday at 13:00. Press `i`, enter **Print Pickup** on the title line and add a note below the closing `---`. Save and close Vim.
4. Press `Space`, then `f`, and type `print`. The results show **Print Review**, **Print Pickup** and **Hang Prints**. Press `↓`, then `Enter` to open the pickup.
5. Press `Esc` to return to the week. Press `q` to discard the session.

Edit [events.go](events.go) to change the schedule and [kym.tape](kym.tape) to change the keystrokes or timing. The tape waits for specific titles, save confirmations and the search count, so update those checks when changing the story.
