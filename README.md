# ♫ Evyr

A Spotify-like terminal user interface client for [Navidrome](https://www.navidrome.org)
(and any Subsonic-compatible server: Airsonic, Gonic, etc.).

![demo](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go) ![tui](https://img.shields.io/badge/UI-Bubble_Tea-FF69B4)

## Features

- **Connect by URL** — paste your Navidrome server link, username and password on first run (saved to `~/.config/evyr/config.json`)
- **Spotify-style layout** — sidebar navigation, album grid with **cover art rendered in truecolor**, track lists, and an always-visible player bar
- **Playback** — native audio output (no external players required), pause/resume, next/prev, seek, software volume, shuffle and repeat (off/all/one)
- **Streaming with transcoding** — streams mp3 (`format=mp3`, 320 kbps) so any source format works; seeking uses HTTP Range requests for mp3 sources (server-side `timeOffset` as fallback)
- **Library browsing** — Recently added albums, artists, playlists (with covers), all tracks tab, full-text search (songs as list + albums)
- **Sorting** — `ctrl+t` opens a centered modal to pick a sort order for the current tab
- **Playlist controls** — playlist view has "Play playlist" (start from the first track) and "Shuffle and play" (turns shuffle mode on, shuffles everything and starts a random track) buttons; with shuffle mode on — whether toggled with `s` before or after playback starts — the whole list is queued (clicked track first, the rest shuffled)
- **Themes** — built-in presets: spotify, gruvbox, dracula, github, everforest, material, matrix, nord, tokyonight, plus a **custom theme** editor (pick background and accent from swatches, readable colors are derived automatically)
- **Now Playing screen** — press `L` for a full-screen borderless view: a large cover with the title, artist, a **progress bar** and **clickable transport buttons** (prev / play-pause / next) on the left, **synced lyrics from LRCLIB** on the right — 11 double-spaced lines vertically centered around the karaoke-style highlighted line, long lines wrap instead of being cut off (plain, unsynced lyrics supported too)
- **System media integration** — on Linux the app registers as an MPRIS2 player (control playback from your desktop media menu); on Windows it registers as a **system media source (SMTC)**: it appears in the volume flyout / media overlay as "Evyr" with playback buttons, track title/artist/album, a cover-art thumbnail and a seek bar, and hardware media keys work globally (plain hotkeys as fallback if SMTC is unavailable)
- **Discord Rich Presence** — shows "Listening to Evyr" with the current track and artist, a live **progress bar** while music is playing, a play/pause badge icon on the cover, the "Evyr v<version>" icon tooltip and a "Get Evyr" button (works when Discord is running). **BETA:** the large icon can be replaced with the *actual track cover art* — off by default, enable it in Settings ("Discord: track cover (BETA)"); the cover is uploaded to an ephemeral relay service and expires automatically
- **Scrobbling** — reports "now playing" to Navidrome when a track starts and records the play when it finishes (play counts, last.fm scrobbling via Navidrome work as usual)
- **Auto updates** — the app checks GitHub for a newer release on start and offers to update in place; Discord RPC, scrobbling and the update check can each be toggled in Settings (plus a manual "Check updates" button)
- **Mouse support** — click sidebar, album/song cards, theme list, player buttons; scroll with the wheel
- **Runs as `evyr`** — one static binary: install it once (`make install` or the install script) and launch it by typing `evyr` in any terminal

## Screenshots

| | |
|---|---|
| ![Home page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Homepage.png) | ![Artist page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Artistpage.png) |
| ![Playlists page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Playlistpage.png) | ![Tracks page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Trackspage.png) |
| ![Search page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Seatchpage.png) | ![Sort modal](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Sortpage.png) |
| ![Settings page](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Settingspage.png) | ![Now Playing](https://raw.githubusercontent.com/Darknife339/just-pictures/refs/heads/main/Nowplayingmodal.png) |

## Install

Ready-to-use binaries are published on the [releases page](https://github.com/idkwhattowritehere-production/Evyr/releases) —
`evyr.exe` for Windows and `evyr` for Linux. Every tagged version
(e.g. `v0.1.2`) is built automatically by GitHub Actions.

Or build from source — requires Go 1.22+ and a C compiler (gcc/clang); audio uses bundled miniaudio via cgo:

```bash
make build && ./evyr
```

Linux audio output uses ALSA; on minimal systems install `libasound2-dev` (Debian/Ubuntu)
or `alsa-lib-devel` (Fedora) before building.

### Console command

Evyr is a single self-contained binary, so it becomes a console command as soon as
that binary is on your `PATH` — then you can just type `evyr` in any terminal and
the interface opens.

**Linux** — either build and install from source:

```bash
make install                  # -> /usr/local/bin (needs root)
make install PREFIX=~/.local  # -> ~/.local/bin (no root required)
```

or download the latest release binary automatically:

```bash
curl -fsSL https://raw.githubusercontent.com/idkwhattowritehere-production/Evyr/main/scripts/install.sh | sh
```

(installs to `~/.local/bin`; add `--system` for `/usr/local/bin`. If `~/.local/bin`
is not on your `PATH`, the script prints the exact `export PATH=...` line to add
to your shell profile.)

**Windows** — the same one-liner in PowerShell (no execution-policy changes
needed, installs per-user):

```powershell
irm https://raw.githubusercontent.com/idkwhattowritehere-production/Evyr/main/scripts/install.ps1 | iex
```

It downloads the latest `evyr.exe` into `%LOCALAPPDATA%\Programs\evyr`, adds that
to your user `PATH` and records the install location so the in-app updater can
replace the binary automatically. Restart the terminal, and `evyr` works in cmd,
PowerShell and Windows Terminal. For a system-wide install into Program Files,
download the script and run it as Administrator: `.\install.ps1 -System`.
(Manual alternative: copy `evyr.exe` to any folder on your `PATH` — the app will
then simply open the releases page when an update is available instead of
updating itself.)

## Usage

Run `evyr`, then:

1. Paste your server URL (e.g. `http://navidrome.local:4533`), username and password
2. Press `enter` to connect

### Keys

| Key | Action |
|---|---|
| `1`–`6`, `tab` | Switch tab / focus sidebar |
| `ctrl+t` | Sort modal (Home: added/title/artist/year/random, Artists, Playlists, Tracks) |
| `↑` `↓` `←` `→` | Navigate |
| `enter` | Play track / open album or playlist |
| `space` | Play / pause |
| `n` / `p` | Next / previous track |
| `,` / `.` | Seek −5s / +5s |
| `+` / `-` / `m` | Volume up / down / mute (5% step) |
| `shift+↑` / `shift+↓` | Volume up / down (1% step) |
| `s` / `r` | Shuffle / repeat mode |
| `/` | Search |
| `L` | Now Playing screen (lyrics via LRCLIB, karaoke scroll) |
| `esc` | Back |
| `?` | Help |
| `q` | Quit |

## Architecture

```
main.go                  entry point
internal/config/         config load/save
internal/subsonic/       Subsonic API client (auth token+salt, streaming, covers)
internal/player/         audio engine: miniaudio output + streaming mp3 decode
internal/lrclib/         LRCLIB client: synced/plain lyrics fetching and LRC parsing
internal/media/          OS media integration: MPRIS2 (Linux), SMTC media source (Windows)
internal/discord/        Discord Rich Presence (IPC protocol, no dependencies)
internal/version/        client version constant
internal/ui/             Bubble Tea app: views, cover renderer, login form
```

## License

MIT
