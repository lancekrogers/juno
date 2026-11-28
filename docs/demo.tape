# Renders docs/demo.gif and docs/demo.png: the whole conversation on the small
# test folder, from recorded phrases. Run with `just demo film`.
Output docs/demo.gif
Set Shell bash
Set FontSize 15
Set Width 1180
Set Height 1010
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 40ms
Hide
Type "export PS1='$ ' && clear"
Enter
Show
Type "just demo replay"
Sleep 600ms
Enter
Sleep 22s
Screenshot docs/demo.png
Sleep 3s
