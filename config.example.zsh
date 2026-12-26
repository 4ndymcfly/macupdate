# macupdate configuration. Copy it to ~/.config/macupdate/config.zsh
# Everything here is optional: without this file macupdate works with empty lists.
# The dashboard and the console version share it. Remove the leading "#" to use a line.

# Language of the interface: auto (your Mac's), en or es.
#UI_LANG=auto

# Apps that update themselves, but that you want updated through Homebrew anyway.
# Homebrew skips them by default. Names as in: brew list --cask
#GREEDY_CASKS=(google-chrome visual-studio-code)

# Casks that ship a manual installer: macupdate only tells you there is a new version.
#MANUAL_CASKS=(some-manual-installer)

# Casks installed from a .pkg do not say which app they install. Tell macupdate, so
# it can ask before closing it. Format: "cask:/path/to/App.app"
#PKG_APPS=(
#  "microsoft-word:/Applications/Microsoft Word.app"
#)

# Menu bar helpers that do not come back by themselves after an update.
# Format: "cask:launchd-label:/path/to/Helper.app"
#RELAUNCH_CASKS=(
#  "some-app:com.example.helper:/Applications/Some App.app/Contents/Library/LoginItems/Helper.app"
#)

# How many logs to keep in ~/Library/Logs/macupdate
#LOG_KEEP=5
