# Run from the repository root. Only the offline demo is launched.
Output dist/kym-demo.mp4
Output dist/kym-demo.gif
Require go
Require vim
Set Shell "bash"
Set FontFamily "Menlo"
Set FontSize 18
Set Width 1920
Set Height 1080
Set Padding 24
Set Framerate 24
Set Theme "Catppuccin Mocha"
Set CursorBlink false
Set TypingSpeed 80ms
Env VISUAL "vim -Nu demo/vimrc -i NONE -n"

Hide
Type@1ms "env -u NO_COLOR go run -buildvcs=false ./demo"
Enter
Wait+Screen@90s /Photo Walk/
Sleep 300ms
Show
Sleep 2s

# Cross Saturday into the next week and open Tuesday's review.
Type "l"
Wait+Screen /Book Market/
Sleep 1100ms
Type@420ms "ll"
Sleep 900ms
Enter
Wait+Screen /Choose six portraits/
Sleep 1800ms

# Change only the first word of the title in Vim.
Type "e"
Wait+Screen /title: Photo Review/
Sleep 850ms
Type@110ms "5GWcw"
Type@170ms "Print"
Escape
Sleep 650ms
Type ":wq"
Enter
Wait+Screen /Event saved/
Wait+Screen /Print Review/
Sleep 1500ms

# Wednesday at 13:00 is free.
Type@280ms "ljjj"
Sleep 650ms
Type "i"
Wait+Screen /title:/
Sleep 650ms
Type "5GA"
Type@110ms "Print Pickup"
Escape
Type "GA"
Type@65ms "Collect six portraits from the lab."
Escape
Sleep 700ms
Type ":wq"
Enter
Wait+Screen /Event created/
Wait+Screen /Print Pickup/
Sleep 1600ms

# Find the edited review, the new pickup and Thursday's hanging session.
Space
Sleep 550ms
Type "f"
Wait+Screen /Filter by title/
Sleep 850ms
Type@230ms "print"
Wait+Screen /3\/21/
Sleep 1100ms
Down
Wait+Screen /Collect six portraits/
Sleep 1500ms
Enter
Wait+Screen /dd Delete/
Sleep 1300ms
Escape
Wait+Screen /Space f Search/
Sleep 2s
Hide
Type "q"
