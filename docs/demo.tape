# VHS demo tape for lldap-tui
# Record locally with: vhs docs/demo.tape

Output docs/assets/demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 1200
Set Height 720
Set Theme "Catppuccin Mocha"

Type "./bin/lldap-tui --demo"
Enter
Sleep 1.5s

# Browse users and custom attributes
Down
Sleep 800ms
Down
Sleep 800ms

# Switch to Groups and Schema tabs
Type "2"
Sleep 1s
Type "3"
Sleep 1s

# Open Command Palette
Ctrl+P
Sleep 800ms
Type "theme"
Sleep 700ms
Enter
Sleep 1s

# Preview another theme and cancel back
Down
Sleep 600ms
Down
Sleep 600ms
Escape
Sleep 600ms

# Open debug log drawer briefly
Type "~"
Sleep 900ms
Type "~"
Sleep 500ms

# Quit cleanly
Type "q"
Sleep 500ms
