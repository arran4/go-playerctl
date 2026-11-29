% PLAYERCTL-GO(1)

# NAME

playerctl-go - control MPRIS media players from the Go port CLI

# SYNOPSIS

`goplayerctl [-v, --version] [-l, --list-all] [-a, --all-players] [-p, --player NAMES] [-i, --ignore-player NAMES] [-f, --format TEMPLATE] [-F, --follow] [--copy] [--follow-interval DURATION] COMMAND`

# DESCRIPTION

The Go port of `playerctl` controls media players implementing the MPRIS D-Bus interfaces.

# COMMANDS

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
- `playing`
- `playlist`
- `tracklist`
- `dump`
- `dump-json`
- `tui`
- `daemon`
- `mock`
- `url`
- `loop [None|Track|Playlist]`
- `shuffle [On|Off|Toggle]`
- `volume [level]`
- `position [offset]`
- `rate [level]`
- `open <uri>`
- `version`
- `help`

# OPTIONS

- `-p, --player`: comma-separated instance list.
- `-i, --ignore-player`: comma-separated instance ignore list.
- `-a, --all-players`: target all discovered players.
- `-l, --list-all`: print discovered player names.
- `-f, --format`: Go template format string.
- `--template-help`: print detailed help for format templates and exit.
- `-F, --follow`: keep polling and print value changes.
- `--copy`: copy the command's rendered stdout to the system clipboard.
- `--follow-interval`: polling interval (default: 1s).
- `--indent`: indent string for JSON output.
- `--json`: output in JSON format.
- `--tui-scheme`: TUI control scheme (arrow, vim, winamp, emacs).
- `-v, --version`: print version string.
- `-h, --help`: show command usage.

# EXAMPLES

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

# print the current playing media url
goplayerctl url

# print spotify's media url
goplayerctl --player spotify url

# copy the media url to the clipboard
goplayerctl --copy url

# copy a formatted string to the clipboard
goplayerctl --copy --format '{{.artist}} - {{.title}}' metadata
```

The `url` command queries `xesam:url` and accepts any non-empty URI. With no
explicit player, players are ranked Playing, Paused, then Stopped, and the first
player with a URL is used. An explicit comma-separated player list is searched
only in the given order. With `--all-players`, every selected URL is rendered
using the normal all-player prefix. Query failures are diagnosed per player;
when another selected player succeeds, the all-player command remains
successful, consistently with other all-player commands.

`--copy` preserves stdout and writes the complete final rendered output to the
native system clipboard once. It supports finite output commands, including
`dump` and `dump-json`. It is not supported with `--follow`, `tui`, `daemon`, or
`mock`.

# FORMAT STRINGS

The Go port of `playerctl` uses standard Go `text/template` syntax for formatting output.

## Variables

The following variables are available in the template context:

- `.player`: The name of the player instance.
- `.status`: The playback status (e.g., Playing, Paused, Stopped).
- `.title`: The title of the current track.
- `.artist`: The artist of the current track.
- `.album`: The album of the current track.

## Functions

The following custom functions are available:

- `lc`: Lowercase string.
- `uc`: Uppercase string.
- `default <fallback> <value>`: Return fallback if value is empty.
- `duration <value>`: Format duration value.
- `markup_escape <value>`: HTML escape string.
- `emoji <status>`: Return an emoji for playback status.
- `trunc <max> <value>`: Truncate string to max length.
- `add <a> <b>`: Add two integers.
- `sub <a> <b>`: Subtract two integers.

# SEE ALSO

`README.md`, `cmd/goplayerctl/main.go`
