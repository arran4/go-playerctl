package cli

import (
	"fmt"
	"io"
	"time"

	"github.com/arran4/go-playerctl/cmd"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

// Root is a subcommand `goplayerctl` -- Control MPRIS media players from the command line.
// Requires: ProvideOptions, ProvideSelectedPlayers, ProvideRankedPlayers
//
// Flags:
//
//	player: -p --player A comma separated list of names of players to control
//	ignorePlayer: -i --ignore-player A comma separated list of names of players to ignore
//	allPlayers: -a --all-players Target all available players
//	listAll: -l --list-all List the names of running players that can be controlled
//	format: -f --format A format string for printing properties and metadata
//	follow: -F --follow Block and append lines to output when status or metadata changes
//	copyFlag: --copy Copy the command's rendered stdout to the system clipboard
//	followInterval: --follow-interval (default: 1s) Polling interval for follow mode
//	indent: --indent Indent string for JSON output (e.g. '  ' or '\t')
//	jsonFlag: --json Output in JSON format (e.g. for dump)
//	tuiScheme: --tui-scheme (default: "arrow") Select TUI keybinding scheme (arrow, vim, winamp, emacs)
//	templateHelp: --template-help Print detailed help for format templates and exit
//	v: -v Print version information and exit
//	internalClipboardOwner: --internal-clipboard-owner Internal clipboard owner mode
//	Runtime: (root context) Invocation runtime
func Root(
	player []string,
	ignorePlayer []string,
	allPlayers bool,
	listAll bool,
	format string,
	follow bool,
	copyFlag bool,
	followInterval time.Duration,
	indent string,
	jsonFlag bool,
	tuiScheme string,
	templateHelp bool,
	v bool,
	internalClipboardOwner bool,
	Runtime *Runtime,
) error {
	if internalClipboardOwner {
		code := runClipboardOwnerFromRuntime(Runtime)
		if code == 0 {
			return nil
		}
		return &cmd.ErrExitCode{Code: code}
	}
	if v {
		printVersion(Runtime.out())
		return nil
	}
	if templateHelp {
		printTemplateHelp(Runtime.out())
		return nil
	}
	if listAll {
		manager, err := NewPlayerManager(playerctl.SourceNone)
		if err != nil {
			fmt.Fprintf(Runtime.errOut(), "failed to list players: %v\n", err)
			return &cmd.ErrExitCode{Code: 1}
		}
		for _, name := range manager.PlayerNames() {
			fmt.Fprintln(Runtime.out(), name.Instance)
		}
		return nil
	}
	return cmd.ErrPrintHelp
}

// Play is a subcommand `goplayerctl play` -- Command the player to play.
func Play(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("play", opts, sel)
}

// Pause is a subcommand `goplayerctl pause` -- Command the player to pause.
func Pause(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("pause", opts, sel)
}

// PlayPause is a subcommand `goplayerctl play-pause` -- Command the player to toggle between play/pause.
// Aliases: playpause
func PlayPause(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("play-pause", opts, sel)
}

// Stop is a subcommand `goplayerctl stop` -- Command the player to stop.
func Stop(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("stop", opts, sel)
}

// Next is a subcommand `goplayerctl next` -- Command the player to skip to the next track.
func Next(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("next", opts, sel)
}

// Previous is a subcommand `goplayerctl previous` -- Command the player to skip to the previous track.
func Previous(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("previous", opts, sel)
}

// Playing is a subcommand `goplayerctl playing` -- Print a 1 liner of what's playing.
func Playing(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("playing", opts, sel)
}

// Playlist is a subcommand `goplayerctl playlist` -- List the playlists available on the player.
func Playlist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("playlist", opts, sel)
}

// Tracklist is a subcommand `goplayerctl tracklist` -- List the tracks available on the player's tracklist.
func Tracklist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("tracklist", opts, sel)
}

// Status is a subcommand `goplayerctl status` -- Get the play status of the player.
func Status(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runMetadataQuery("status", opts, sel, opts.CLI)
}

// Metadata is a subcommand `goplayerctl metadata` -- Get metadata information for the current track.
//
// Flags:
//
//	key: @1 (optional) Optional metadata key to query
func Metadata(key string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	if key != "" {
		cliOpts.Args = []string{key}
	}
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Format is a subcommand `goplayerctl format` -- Print the metadata according to a template string.
//
// Flags:
//
//	template: @1 (optional) Format template string
func Format(template string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if template == "" {
		fmt.Fprintln(opts.errOut(), "format command requires a template string")
		return &cmd.ErrExitCode{Code: 2}
	}
	cliOpts := opts.CLI
	cliOpts.Format = template
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Album is a subcommand `goplayerctl album` -- Print the album of the current track.
func Album(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.album}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Artist is a subcommand `goplayerctl artist` -- Print the artist of the current track.
func Artist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.artist}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Title is a subcommand `goplayerctl title` -- Print the title of the current track.
func Title(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.title}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Track is a subcommand `goplayerctl track` -- Print the track number of the current track.
func Track(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = `{{ index . "xesam:trackNumber" }}`
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// URL is a subcommand `goplayerctl url` -- Print the xesam:url metadata of the current track.
func URL(opts *Options, ranked func() (*RankedPlayers, error)) error {
	if err := rejectFollow(opts); err != nil {
		return err
	}
	players, err := ranked()
	if err != nil {
		return err
	}
	return executeWithCopy(opts, func(rendered io.Writer) int {
		return renderURLs(players.Instances, rendered, opts.errOut(), opts.CLI.AllPlayers, len(opts.Players) > 0)
	})
}

// Loop is a subcommand `goplayerctl loop` -- Print or set the loop status (None, Track, Playlist).
//
// Flags:
//
//	status: @1 (optional) Loop status to set
func Loop(status string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if status == "" {
		return runPlayerAction("loop", opts, sel)
	}
	return runPlayerAction("loop", opts, sel, status)
}

// Shuffle is a subcommand `goplayerctl shuffle` -- Print or set the shuffle status (On, Off, Toggle).
//
// Flags:
//
//	status: @1 (optional) Shuffle status to set
func Shuffle(status string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if status == "" {
		return runPlayerAction("shuffle", opts, sel)
	}
	return runPlayerAction("shuffle", opts, sel, status)
}

// Rate is a subcommand `goplayerctl rate` -- Print or set the playback rate.
//
// Flags:
//
//	level: @1 (optional) Playback rate to set
func Rate(level string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if level == "" {
		return runPlayerAction("rate", opts, sel)
	}
	return runPlayerAction("rate", opts, sel, level)
}

// Open is a subcommand `goplayerctl open` -- Command for the player to open given URI.
//
// Flags:
//
//	uri: @1 (optional) URI to open
func Open(uri string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if uri == "" {
		return runPlayerAction("open", opts, sel)
	}
	return runPlayerAction("open", opts, sel, uri)
}

// Volume is a subcommand `goplayerctl volume` -- Print or set the volume level from 0.0 to 1.0.
//
// Flags:
//
//	args: (unmatched) Optional volume level or signed offset
func Volume(args []string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	val, err := validateSignedOperand(args)
	if err != nil {
		fmt.Fprintln(opts.errOut(), err.Error())
		return &cmd.ErrExitCode{Code: 2}
	}
	if val == "" {
		return runPlayerAction("volume", opts, sel)
	}
	return runPlayerAction("volume", opts, sel, val)
}

// Position is a subcommand `goplayerctl position` -- Print position or seek forward/backward in seconds.
//
// Flags:
//
//	args: (unmatched) Optional position or signed offset
func Position(args []string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	val, err := validateSignedOperand(args)
	if err != nil {
		fmt.Fprintln(opts.errOut(), err.Error())
		return &cmd.ErrExitCode{Code: 2}
	}
	if val == "" {
		return runPlayerAction("position", opts, sel)
	}
	return runPlayerAction("position", opts, sel, val)
}

// Dump is a subcommand `goplayerctl dump` -- Dump the raw metadata payload in a human-readable format.
func Dump(opts *Options, sel func() (*SelectedPlayers, error)) error {
	if err := rejectFollow(opts); err != nil {
		return err
	}
	players, err := sel()
	if err != nil {
		return err
	}
	return executeWithCopy(opts, func(rendered io.Writer) int {
		return RenderDump(players.Instances, rendered, opts.errOut(), opts.CLI)
	})
}

// DumpJSON is a subcommand `goplayerctl dump-json` -- Dump the raw metadata payload as JSON.
func DumpJSON(opts *Options, sel func() (*SelectedPlayers, error)) error {
	if err := rejectFollow(opts); err != nil {
		return err
	}
	players, err := sel()
	if err != nil {
		return err
	}
	cliOpts := opts.CLI
	cliOpts.JSON = true
	return executeWithCopy(opts, func(rendered io.Writer) int {
		return RenderDump(players.Instances, rendered, opts.errOut(), cliOpts)
	})
}

// TUI is a subcommand `goplayerctl tui` -- Enter the experimental text user interface.
func TUI(opts *Options) error {
	if err := rejectNonFinite(opts, "tui"); err != nil {
		return err
	}
	instances := SelectPlayers(opts.Players, opts.IgnorePlayers, opts.CLI.AllPlayers, false)
	code := RunTUI(instances, opts.out(), opts.errOut(), opts.CLI)
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}

// Mock is a subcommand `goplayerctl mock` -- Start a mock MPRIS player on the session D-Bus.
func Mock(opts *Options) error {
	if err := rejectNonFinite(opts, "mock"); err != nil {
		return err
	}
	code := RunMock(opts.out(), opts.errOut())
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}

// Daemon is a subcommand `goplayerctl daemon` -- Run the playerctld active-player daemon.
//
// Flags:
//
//	once: --once Refresh players once and print order
//	refreshInterval: --refresh-interval (default: 2s) Refresh interval
//	extra: ... Optional legacy '--'-escaped daemon flags
func Daemon(once bool, refreshInterval time.Duration, opts *Options, extra ...string) error {
	if err := rejectNonFinite(opts, "daemon"); err != nil {
		return err
	}
	once, refreshInterval, versionFlag, err := parseLegacyDaemonFlags(extra, once, refreshInterval, opts.errOut())
	if err != nil {
		return err
	}
	if versionFlag {
		printVersion(opts.out())
		return nil
	}
	code := RunDaemon(once, refreshInterval, opts.out(), opts.errOut())
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}
