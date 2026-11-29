package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/arran4/go-playerctl/cmd"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

// Root is a subcommand `goplayerctl` -- Control MPRIS media players from the command line.
// CLI-Parser: gnu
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
//	followInterval: --follow-interval (default: "1s") Polling interval for follow mode
//	indent: --indent Indent string for JSON output (e.g. '  ' or '\t')
//	jsonFlag: --json Output in JSON format (e.g. for dump)
//	tuiScheme: --tui-scheme (default: "arrow") Select TUI keybinding scheme (arrow, vim, winamp, emacs)
//	templateHelp: --template-help Print detailed help for format templates and exit
//	versionFlag: -v --version Print version information and exit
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
	followInterval string,
	indent string,
	jsonFlag bool,
	tuiScheme string,
	templateHelp bool,
	versionFlag bool,
	internalClipboardOwner bool,
	Runtime *Runtime,
) error {
	if followInterval != "" {
		if _, err := time.ParseDuration(followInterval); err != nil {
			return &cmd.UsageError{
				CommandPath: "goplayerctl",
				Flag:        "follow-interval",
				Kind:        cmd.UsageInvalidValue,
				Err:         err,
				Message:     fmt.Sprintf("invalid value %q for flag -follow-interval: %v", followInterval, err),
			}
		}
	}
	if internalClipboardOwner {
		code := runClipboardOwnerFromRuntime(Runtime)
		if code == 0 {
			return nil
		}
		return &cmd.ErrExitCode{Code: code}
	}
	if versionFlag {
		v, c, d := currentBuildInfo()
		fmt.Fprintf(Runtime.out(), "goplayerctl %s (commit: %s, date: %s)\n", v, c, d)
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
	fmt.Fprintf(Runtime.errOut(), "Usage: %s [OPTION...] COMMAND\n\nUse '%s help' for more information.\n", programName(), programName())
	return &cmd.ErrExitCode{Code: 2}
}

// Play is a subcommand `goplayerctl play` -- Command the player to play.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Play(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("play", opts, sel)
}

// Pause is a subcommand `goplayerctl pause` -- Command the player to pause.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Pause(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("pause", opts, sel)
}

// PlayPause is a subcommand `goplayerctl play-pause` -- Command the player to toggle between play/pause.
// Aliases: playpause
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func PlayPause(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("play-pause", opts, sel)
}

// Stop is a subcommand `goplayerctl stop` -- Command the player to stop.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Stop(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("stop", opts, sel)
}

// Next is a subcommand `goplayerctl next` -- Command the player to skip to the next track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Next(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("next", opts, sel)
}

// Previous is a subcommand `goplayerctl previous` -- Command the player to skip to the previous track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Previous(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("previous", opts, sel)
}

// Playing is a subcommand `goplayerctl playing` -- Print a 1 liner of what's playing.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Playing(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("playing", opts, sel)
}

// Playlist is a subcommand `goplayerctl playlist` -- List the playlists available on the player.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Playlist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("playlist", opts, sel)
}

// Tracklist is a subcommand `goplayerctl tracklist` -- List the tracks available on the player's tracklist.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Tracklist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runPlayerAction("tracklist", opts, sel)
}

// Status is a subcommand `goplayerctl status` -- Get the play status of the player.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
func Status(opts *Options, sel func() (*SelectedPlayers, error)) error {
	return runMetadataQuery("status", opts, sel, opts.CLI)
}

// Metadata is a subcommand `goplayerctl metadata` -- Get metadata information for the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
//
// Flags:
//
//	args: (unmatched) Template string and optional trailing arguments
func Format(args []string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if len(args) == 0 {
		fmt.Fprintln(opts.errOut(), "format command requires a template string")
		return &cmd.ErrExitCode{Code: 2}
	}
	first := args[0]
	if strings.HasPrefix(first, "--") || strings.HasPrefix(first, "++") ||
		(len(first) >= 2 && (first[0] == '-' || first[0] == '+') && ((first[1] >= 'a' && first[1] <= 'z') || (first[1] >= 'A' && first[1] <= 'Z'))) {
		fmt.Fprintf(opts.errOut(), "unknown flag: %s\n", first)
		return &cmd.ErrExitCode{Code: 2}
	}
	cliOpts := opts.CLI
	cliOpts.Format = first
	cliOpts.Args = args[1:]
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Album is a subcommand `goplayerctl album` -- Print the album of the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
func Album(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.album}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Artist is a subcommand `goplayerctl artist` -- Print the artist of the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
func Artist(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.artist}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Title is a subcommand `goplayerctl title` -- Print the title of the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
func Title(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = "{{.title}}"
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// Track is a subcommand `goplayerctl track` -- Print the track number of the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy
func Track(opts *Options, sel func() (*SelectedPlayers, error)) error {
	cliOpts := opts.CLI
	cliOpts.Format = `{{ index . "xesam:trackNumber" }}`
	return runMetadataQuery("metadata", opts, sel, cliOpts)
}

// URL is a subcommand `goplayerctl url` -- Print the xesam:url metadata of the current track.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func URL(opts *Options, ranked func() (*RankedPlayers, error)) error {
	players, err := ranked()
	if err != nil {
		return err
	}
	return executeWithCopy(opts, func(rendered io.Writer) int {
		return renderURLs(players.Instances, rendered, opts.errOut(), opts.CLI.AllPlayers, len(opts.Players) > 0)
	})
}

// Loop is a subcommand `goplayerctl loop` -- Print or set the loop status (None, Track, Playlist).
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func Dump(opts *Options, sel func() (*SelectedPlayers, error)) error {
	players, err := sel()
	if err != nil {
		return err
	}
	return executeWithCopy(opts, func(rendered io.Writer) int {
		return RenderDump(players.Instances, rendered, opts.errOut(), opts.CLI)
	})
}

// DumpJSON is a subcommand `goplayerctl dump-json` -- Dump the raw metadata payload as JSON.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow
func DumpJSON(opts *Options, sel func() (*SelectedPlayers, error)) error {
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
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow, RejectCopyTUI
func TUI(opts *Options) error {
	instances := SelectPlayers(opts.Players, opts.IgnorePlayers, opts.CLI.AllPlayers, false)
	code := RunTUI(instances, opts.out(), opts.errOut(), opts.CLI)
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}

// Mock is a subcommand `goplayerctl mock` -- Start a mock MPRIS player on the session D-Bus.
// CLI-Parser: plus-minus
// Requires: RejectFollowAndCopy, RejectFollow, RejectCopyMock
func Mock(opts *Options) error {
	code := RunMock(opts.out(), opts.errOut())
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}

// Daemon is a subcommand `goplayerctl daemon` -- Run the playerctld active-player daemon.
// CLI-Parser: gnu
// Requires: RejectFollowAndCopy, RejectFollow, RejectCopyDaemon
//
// Flags:
//
//	once: --once Refresh players once and print order
//	refreshInterval: --refresh-interval (default: 2s) Refresh interval
//	versionFlag: -v --version Print version
func Daemon(once bool, refreshInterval time.Duration, versionFlag bool, opts *Options) error {
	if versionFlag {
		v, c, d := currentBuildInfo()
		fmt.Fprintf(opts.out(), "goplayerctl %s (commit: %s, date: %s)\n", v, c, d)
		return nil
	}
	code := RunDaemon(once, refreshInterval, opts.out(), opts.errOut())
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	return nil
}
