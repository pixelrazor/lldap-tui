# VHS demo tape for lldap-tui
# Record locally with: vhs docs/demo.tape

Output docs/assets/demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 1220
Set Height 720
Set Padding 10
Set Margin 18
Set MarginFill "#cba6f7"
Set BorderRadius 12
Set WindowBar Colorful
Set WindowBarSize 36
Set Framerate 24
Set TypingSpeed 35ms
Set CursorBlink false
Set Theme "Catppuccin Mocha"

# Boot straight into the full-screen Users split-pane view
Hide
Type "./bin/lldap-tui --demo"
Enter
Sleep 1.2s
Show
Sleep 1.2s

# Browse users and rich details (custom attributes & groups)
Down
Sleep 1.1s
Down
Sleep 700ms

# Live filter the user list
Type "/"
Sleep 300ms
Type "alice"
Sleep 900ms
Escape
Sleep 450ms

# Create a new user via modal form with live refresh & toast
Type "n"
Sleep 550ms
Type "maya"
Tab
Sleep 150ms
Type "maya@example.com"
Tab
Sleep 150ms
Type "Maya Lin"
Tab
Sleep 150ms
Type "Maya"
Tab
Sleep 150ms
Type "Lin"
Sleep 450ms
Enter
Sleep 750ms
Down@140ms 3
Sleep 850ms

# Assign group membership via multi-select checklist (+1 / -0 live diff)
Type "g"
Sleep 550ms
Down
Sleep 300ms
Space
Sleep 750ms
Enter
Sleep 1s

# Verify bidirectional sync on Groups tab, then inspect custom Schema attribute
Type "2"
Sleep 650ms
Down
Sleep 1.1s
Type "3"
Sleep 800ms
Down@120ms 4
Sleep 1s

# Open Command Palette and live-preview all 6 built-in themes
Ctrl+P
Sleep 750ms
Type "theme"
Sleep 650ms
Enter
Sleep 500ms
Down
Sleep 950ms
Down
Sleep 650ms
Down
Sleep 650ms
Down
Sleep 650ms
Down
Sleep 700ms
Escape
Sleep 650ms

# Return to Users tab for a seamless loop, then exit off-camera
Type "1"
Sleep 700ms
Hide
Type "q"
Sleep 300ms
