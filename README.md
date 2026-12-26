<div align="center">

<img src="assets/logo.svg" width="112" alt="macupdate logo">

# macupdate

**Your Mac, up to date at a glance.**<br>
One terminal dashboard for Homebrew, the App Store, Claude Code, Codex, macOS and the leftovers they pile up.

![macOS](https://img.shields.io/badge/macOS-27-14121f?logo=apple) ![Go](https://img.shields.io/badge/Go-1.27-0e7490?logo=go&logoColor=white) ![Zsh](https://img.shields.io/badge/zsh-script-6d28d9) ![License](https://img.shields.io/badge/license-MIT-15803d)

<img src="assets/demo.gif" width="860" alt="The macupdate dashboard updating several packages, with live progress and download speed">

<sub>All screenshots show made-up data. Try it yourself with <code>macupdate-tui --demo</code>: nothing is touched.</sub>

</div>

## What it does

- **Checks everything at once**: Homebrew formulae and casks, App Store apps, Claude Code, Codex, macOS updates and local Time Machine snapshots.
- **Updates what you select**, with live progress, and verifies the installed version afterwards.
- **Respects your open apps**: it asks before closing a window you are using, and puts every app back the way it was.
- **Cleans temporary files, if you want**: browser and developer caches, old downloads, leftovers of unfinished installs and its own old logs. The dashboard shows what would go and how much space it takes before deleting anything.
- **Explains failures** in plain language: what happened, what it means and what to do next.
- **English and Spanish**, following your Mac's language.

## The dashboard

`macupdate-tui` is the heart of the project: keyboard and mouse, dark and light terminals.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="assets/dashboard-light.png">
  <img src="assets/dashboard-dark.png" alt="Dashboard: status of each component and list of pending updates">
</picture>

<table>
<tr>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="assets/last-run-light.png"><img src="assets/last-run-dark.png" alt="Last run: why an update failed"></picture><br><b>Last run</b>: what failed, why, and what to do</td>
<td width="50%"><picture><source media="(prefers-color-scheme: light)" srcset="assets/cleanup-light.png"><img src="assets/cleanup-dark.png" alt="Cleanup window"></picture><br><b>Cleanup</b>: temporary files, caches and old versions; nothing goes until you confirm</td>
</tr>
<tr>
<td><picture><source media="(prefers-color-scheme: light)" srcset="assets/history-light.png"><img src="assets/history-dark.png" alt="History with charts"></picture><br><b>History</b>: every run, its duration and the space freed</td>
<td><picture><source media="(prefers-color-scheme: light)" srcset="assets/storage-light.png"><img src="assets/storage-dark.png" alt="Storage view"></picture><br><b>Storage</b>: what takes up space</td>
</tr>
</table>

| Key | Action | Key | Action |
|---|---|---|---|
| `↑` `↓` | move | `c` | clean temporary files |
| `space` / `a` | select one / all | `u` | refresh the Homebrew index |
| `return` | update the selected | `s` | stop after the current item |
| `1`–`6` | switch tabs | `?` | all the shortcuts |

## The console version

Prefer a single command? `macupdate` does the whole round, updates **and cleanup**, in one go, asks for administrator approval once and leaves a summary. It also accepts your password.

<img src="assets/console.png" width="720" alt="Console version of macupdate with its final summary">

```sh
macupdate --dry-run            # check only: no sudo, nothing installed or deleted
macupdate --no-cleanup         # update, delete nothing
macupdate --only brew,mas      # just some components
```

## Install

You need [Homebrew](https://brew.sh) and Go. [`mas`](https://github.com/mas-cli/mas) is optional, for App Store apps. Built and tested on macOS 27 with Apple Silicon; other versions are untested.

```sh
brew install go mas
git clone https://github.com/4ndymcfly/macupdate.git
cd macupdate
make install                   # copies macupdate-tui and macupdate to ~/.local/bin
macupdate-tui --demo           # take a look without touching anything
```

If the command is not found, add `~/.local/bin` to your `PATH`. `make uninstall` removes both commands.

### Settings (optional)

```sh
mkdir -p ~/.config/macupdate
cp config.example.zsh ~/.config/macupdate/config.zsh
```

Both versions share that file: apps to force through Homebrew, casks to leave alone, language and how many logs to keep. [`config.example.zsh`](config.example.zsh) explains each option. The console version runs it as zsh code, so only put your own settings there. Without it everything works with empty lists.

## Approving with Touch ID or Apple Watch

App Store apps, some casks and Time Machine snapshots need administrator rights. The dashboard has nowhere to type a password, so it relies on `sudo` being approved with **Touch ID** or your **Apple Watch**. Without that, use the console version for those items.

**Touch ID** (not tested with the dashboard: my Mac has no sensor). Create `/etc/pam.d/sudo_local` from Apple's template and uncomment the `pam_tid.so` line:

```sh
sudo cp -n /etc/pam.d/sudo_local.template /etc/pam.d/sudo_local
sudo nano /etc/pam.d/sudo_local
```

**Apple Watch** (what I use every day), with the open source module [pam-watchid](https://github.com/mostpinkest/pam-watchid):

1. In System Settings, allow your Apple Watch to unlock apps and your Mac.
2. Install the Command Line Tools: `xcode-select --install`
3. Keep a second terminal open with `sudo -s`, in case you need to undo something.
4. Get the module, read its single source file, then build and install it:

   ```sh
   git clone https://github.com/mostpinkest/pam-watchid.git && cd pam-watchid
   swiftc Sources/pam-watchid/pam_watchid.swift -o pam_watchid.so \
     -target arm64-apple-macosx10.15 -emit-library
   sudo mkdir -p /usr/local/lib/pam
   sudo install -o root -g wheel -m 444 pam_watchid.so /usr/local/lib/pam/pam_watchid.so.2
   echo 'auth       sufficient     pam_watchid.so' | sudo tee -a /etc/pam.d/sudo_local
   ```
5. Test it: `sudo -k && sudo -v`. Your watch should ask you to double-click the side button.

To undo it, delete that line from `/etc/pam.d/sudo_local` and remove the `.so.2` file. `pam-watchid` is not my work: all the credit goes to [its authors](#credits).

## What it deletes

The dashboard deletes only what you select in the cleanup window. **The console version cleans at the end of every run** unless you pass `--no-cleanup`.

| Item | What goes | What stays |
|---|---|---|
| Homebrew | downloads, old versions, unused dependencies | installed packages |
| Claude Code | old versions | the active one and any in use |
| npm | damaged or orphaned cache entries | valid cache |
| Time Machine | **local snapshots** on the main disk | backups on your external disk |
| Podcasts | downloaded and streamed episodes | library and playback position |
| Safari, Chrome (dashboard only) | cache | history, sessions, passwords |
| Developer | Go build cache, VS Code installers and leftovers, Mole scans | code, extensions, settings |
| macupdate logs | the oldest ones | the latest 5 (you can change it) |

> [!WARNING]
> If you have no external Time Machine disk, local snapshots may be your only way back to a deleted file. Leave Time Machine unselected in the dashboard, or use `--no-cleanup` in the console.

## How it works

- The dashboard is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea). Queries and changes go through two separate closed lists of allowed commands: anything else is refused.
- The console version is a standalone zsh script. Both share the lock, the settings, the logs and the history in `~/Library/Logs/macupdate`, so they never run at the same time.
- macupdate itself collects nothing and sends nothing: it only calls the tools you already have.

```sh
make test                      # dashboard and script, in both languages, with simulated commands
```

## Credits

- [Bubble Tea, Bubbles and Lip Gloss](https://github.com/charmbracelet), by Charm; [creack/pty](https://github.com/creack/pty).
- [mas](https://github.com/mas-cli/mas), the App Store command line.
- Apple Watch approval: [mostpinkest/pam-watchid](https://github.com/mostpinkest/pam-watchid), a fork of [biscuitehh/pam-watchid](https://github.com/biscuitehh/pam-watchid), itself a fork of [Reflejo/pam-touchID](https://github.com/Reflejo/pam-touchID).

macupdate is an independent project, not affiliated with Apple, Homebrew, Anthropic or OpenAI.

## License

[MIT](LICENSE)
