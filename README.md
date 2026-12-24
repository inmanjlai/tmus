# tmus

A Jellyfin music player for the Linux terminal, built with Go, Bubble Tea, Bubbles, Lip Gloss and libmpv.

## Looking for local playback?

**[tmus 0.5.1](https://pypi.org/project/tmus/0.5.1/) is the last version that plays local music folders with VLC.** Version 1.0.0 requires a Jellyfin server and Linux. To keep local playback, install the older version with VLC available on your system.

```sh
pipx install --force 'tmus==0.5.1'
```

Want local playback in the new player? [Open a GitHub issue](https://github.com/inmanjlai/tmus/issues/new?title=Local%20playback) and tell me how you use it. I may bring it back if there's interest.

## Installing the 1.0 release

The PyPI source package builds a native executable on installation. Install Go 1.26+, GCC, pkg-config and libmpv development files first. Ensure Go is on PATH. The first build downloads Go modules. Python 3.10+ is required for the package installer. Use `pipx install tmus==1.0.0`, then `pipx upgrade tmus` for future releases. Run `tmus` from your shell. The examples below use a local build.

## Run

From this directory, run `./tmus`. Enter your server URL, username and password. Press Ctrl+R on the sign-in screen or start with `./tmus --remember` to save the session token in your desktop keyring using secret-tool. The keyring stores one session. Run `./tmus --logout` to revoke and remove it. The password is never saved. Without a saved session or --remember, login lasts until exit.

Enter the HTTPS base URL with any reverse proxy base path, excluding /web. HTTP exposes credentials and audio. API redirects are disabled. Optional --server and --user flags or TMUS_SERVER and TMUS_USER environment variables prefill the prompts. The password is never saved. Audio uses direct streaming without transcoding.

| Keys | Action |
| --- | --- |
| 1–6 | Tracks, artists, albums, playlists, favorite tracks, queue |
| Tab / Shift-Tab or h / l or ← / → | Change sections |
| j / k or ↓ / ↑ | Move selection |
| g / G | First / last |
| Enter | Open a collection or play from the current list |
| / | Search current list, Enter accepts |
| Esc | Clear search or return to collection list |
| f | Toggle track favorite on Jellyfin |
| a / d | Queue track / remove queue entry |
| Space | Pause or resume |
| [ / ] | Seek five seconds |
| + / - | Adjust volume |
| n / p | Next / previous |
| r | Repeat one |
| R | Refresh library |
| PgUp / PgDn | Move one page |
| Shift+↑ / Shift+↓ | Scroll untimed lyrics |
| ? | Show keyboard controls |
| q | Quit |

During playback, a right-hand panel shows the cover above the lyrics (stacked above the library in narrower terminals under 72 columns) when Jellyfin supplies artwork or lyrics and the terminal is at least 18 rows tall. Timed lyrics follow playback and seeking. The sidebar centers the cover, track title, artist and album above a lyrics divider. Bubble Tea detects native graphics support (including Kitty) and falls back to colored half blocks. If an album has no cover, tmus checks the track image.

Artists and albums are grouped from the track metadata. Playlist browsing is read-only and filters out non-audio items. The queue lasts for one session.

Audio passes through a temporary loopback HTTP server on 127.0.0.1 so only the Go client handles the Jellyfin authorization header. The server closes when tmus exits.

## Build and test

Use Go 1.26 or later with CGO enabled, a C compiler, pkg-config, and libmpv headers. On EndeavourOS the system packages are go, gcc, pkgconf and mpv. The optional libsecret package provides secret-tool.

```sh
go build -o tmus .
go test ./...
go vet ./...
```

The Go tests use a local mock server and silent libmpv playback. No Jellyfin account is required.


## Preferences

Run `./tmus --config-path` to print the config path and create the file if missing. Linux uses `$XDG_CONFIG_HOME/tmus/config.json` or `~/.config/tmus/config.json` by default. Edit the JSON while tmus is closed. Passwords and session tokens stay out of this file.

| Setting | Default | Behavior |
|---|---|---|
| volume | 75 | Playback volume from 0 to 100, saved on exit |
| repeat_one | false | Repeat the current track, saved on exit |
| section | Tracks | Last open section, saved on exit. Use Tracks, Artists, Albums, Playlists, Favorites or Queue |
| volume_step | 5 | Volume increment from 1 to 100 |
| seek_seconds | 5 | Seek interval from 1 to 3600 seconds |
| hide_artwork | false | Skip fetching and displaying covers when true |
| hide_lyrics | false | Skip fetching and displaying lyrics when true |

The queue contents remain session-only. If tmus reports a config error, fix the indicated field or move the file aside to regenerate defaults at startup.
