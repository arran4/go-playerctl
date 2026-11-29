# go-playerctl

A Go port of Playerctl for controlling MPRIS-compatible media players over D-Bus.

> Status: **Go-complete baseline**. Core CLI, daemon, and library are implemented in Go.

## Installation

You can download pre-compiled binaries for your platform from the [GitHub Releases page](https://github.com/arran4/go-playerctl/releases).

Alternatively, you can install from source using `go install`:

```bash
go install github.com/arran4/go-playerctl/cmd/goplayerctl@latest
```

## Quick start

```bash
go test ./...
goplayerctl --version
goplayerctl daemon --version
```

## CLI usage (`goplayerctl`)

```bash
goplayerctl [flags] <command>
```

### Supported flags

- `-p, --player` comma-separated instance list (for example `vlc,spotify`)
- `-i, --ignore-player` comma-separated instance ignore list
- `-a, --all-players` run query/action for all discovered players
- `-l, --list-all` print discovered player instances
- `-f, --format` output format using Go template syntax
- `-F, --follow` poll and print changes for query commands
- `--copy` copy the final rendered output while still printing it to stdout
- `--follow-interval` polling period for `--follow`
- `--indent` indent string for JSON output (for example `'  '` or `'\t'`)
- `--json` output in JSON format (for example for `dump`)
- `--tui-scheme` TUI control scheme (`arrow`, `vim`, `winamp`, `emacs`)
- `--template-help` print detailed help for format templates and exit
- `-v, --version` print CLI version string
- `-h, --help` show command usage

### Supported commands

- `play`
- `pause`
- `play-pause` / `playpause`
- `stop`
- `next`
- `previous`
- `status`
- `metadata [key]`
- `format [string]`
- `album`
- `artist`
- `title`
- `track`
- `url`
- `playing`
- `loop [None|Track|Playlist]`
- `shuffle [On|Off|Toggle]`
- `volume [level]` (supports absolute values `0.0`–`1.0` and relative `+`/`-` offsets)
- `position [offset]` (supports absolute seconds and relative `+`/`-` offsets)
- `rate [level]`
- `open <uri>`
- `playlist`
- `tracklist`
- `dump`
- `dump-json`
- `tui`
- `daemon`
- `mock`
- `version`
- `help`

### Examples

```bash
# list players
goplayerctl --list-all

# query status for one player
goplayerctl --player vlc status

# query metadata for all players with formatted output
goplayerctl --all-players --format '{{ .player }}: {{ default .title "(none)" }}' metadata

# query metadata for a player showing artist, album, and title
goplayerctl --player spotify --format '{{ default .artist "Unknown Artist" }} - {{ default .album "Unknown Album" }} - {{ default .title "Unknown Title" }}' metadata

# query metadata and playback status together
goplayerctl --player spotify --format '{{ .artist }} - {{ .title }} [{{ .status }}]' metadata

# follow status changes
goplayerctl --player spotify --follow status

# follow metadata and playback status changes
goplayerctl --player spotify --follow --format '{{ .artist }} - {{ .title }} | {{ .status }}' metadata

# print active playlist details via template
goplayerctl --format 'Active Playlist: {{ .activePlaylistName }} ({{ .playlistCount }} total)' metadata

# print out all tracks in the tracklist
goplayerctl --format '{{ range .tracklist }}{{ .title }} by {{ .artist }}{{ "\n" }}{{ end }}' metadata

# print out all available playlists
goplayerctl --format '{{ range .playlists }}Playlist: {{ .name }}{{ "\n" }}{{ end }}' metadata

# print the current playing media url
goplayerctl url

# print spotify's media url
goplayerctl --player spotify url

# copy the media url to the clipboard
goplayerctl --copy url

# copy a formatted string to the clipboard
goplayerctl --copy --format '{{.artist}} - {{.title}}' metadata
```

`url` queries `xesam:url` and accepts any non-empty URI, including `https:`,
`spotify:`, and `file:` URIs. Without `--player`, candidates are ranked Playing,
Paused, then Stopped, and players without a URL are skipped. An explicit
comma-separated player list is searched only in the supplied order.
`--all-players url` retains all-player output and prefixes each result with its
player instance. As with other all-player commands, an unavailable player is
diagnosed while successful player results keep the overall command successful.

`--copy` uses the native system clipboard and copies the complete final output
once per command. It can be combined with finite output commands such as
`metadata`, `title`, `status`, `dump`, and `dump-json`; it cannot be combined
with `--follow`, `tui`, `daemon`, or `mock`.

## TUI usage (`goplayerctl tui`)

![tui-1.png](docs/tui-1.png)

```bash
go run ./cmd/goplayerctl tui [flags]
```

## Daemon usage (`goplayerctl daemon`)

```bash
goplayerctl daemon [flags]
```

### Supported flags

- `--once` refresh and print discovered players once, then exit
- `--refresh-interval` refresh interval for daemon loop
- `--version` print daemon version string

### D-Bus service surface (current)

When not in `--once` mode, daemon attempts to export:

- Bus name: `org.mpris.MediaPlayer2.playerctld`
- Object path: `/org/mpris/MediaPlayer2`
- Interface: `com.github.altdesktop.playerctld`

Methods/properties currently exposed by the Go port:

- methods: `Shift`, `Unshift`
- signals emitted: `ActivePlayerChangeBegin`, `ActivePlayerChangeEnd`
- properties/accessors: `PlayerNames`, `ActivePlayer`

## Signals / Event Subscriptions
If you want to observe asynchronous D-Bus events for a specific player connection (like `TrackAdded` or `Seeked` or `NameOwnerChanged`), you can consume signals using the exported `.Events()` channel on the `Player` struct:

```go
events := p.Events()
for sig := range events {
    fmt.Printf("Received signal: %s from %s\n", sig.Name, sig.Sender)
}
```

## Library usage (`pkg/playerctl`)

The package provides:

- enums and parsers (`PlaybackStatus`, `LoopStatus`, `Source`)
- typed errors (`ErrPlayerNotFound`, `InvalidCommandError`, `FormatError`)
- `Player` with MPRIS property getters/commands/metadata helpers
- `PlayerManager` for discovery/filtering/ordering helpers
- `Formatter` backed by Go `text/template`

### Minimal example

```go
package main

import (
    "fmt"
    "log"

    "github.com/arran4/go-playerctl/pkg/playerctl"
)

func main() {
    p, err := playerctl.NewPlayer("vlc", playerctl.SourceDBusSession)
    if err != nil {
        log.Fatal(err)
    }
    defer p.Close()

    status, err := p.PlaybackStatus()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(status)
}
```

## Formatting model

`Formatter` uses Go `text/template` and supports helper functions:

- `lc`, `uc`
- `default`
- `duration`
- `markup_escape`
- `emoji`
- `trunc`
- `add`, `sub`
- `has_playlist`
- `has_tracklist`

Example:

```bash
goplayerctl --player spotify --format '{{ emoji .status }} {{ default .title "(none)" }}' status

# Only show playlist if it exists
goplayerctl --format '{{ if has_playlist .playlistCount }}Active: {{ .activePlaylistName }}{{ else }}No playlist{{ end }}' metadata

# Print current playback rate
goplayerctl --format 'Rate: {{ .rate }}x' metadata

# Conditionally list tracks only if a tracklist is populated
goplayerctl --format '{{ if has_tracklist .trackCount }}Tracks:\n{{ range .tracklist }}{{ .title }}\n{{ end }}{{ end }}' metadata
```

## Documentation and references

- API Reference: [pkg.go.dev/github.com/arran4/go-playerctl](https://pkg.go.dev/github.com/arran4/go-playerctl)
- Man page source: `doc/playerctl-go.1.md`
- Preformatted manual (included in release archives): `doc/goplayerctl.1`.
  Distributions can install it as `goplayerctl.1` or rename it to match a
  packaged executable (for example, Gentoo's `go-playerctl.1`).
  `go install` only installs the executable; it does not install man pages.

## Development

```bash
go test ./...
go test -race ./...
```

CLI parsing and dispatch under `cmd/goplayerctl` are generated from `internal/cli` using `gosubc` v0.0.35 (`gosubc.mdc`), keeping the application module on Go 1.24 with no runtime dependency on `go-subcommand`:

```bash
gosubc generate --config gosubc.mdc
# or:
go generate ./internal/cli
```
