package cliproof

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/arran4/go-playerctl/cmd"
)

// Runtime holds invocation-scoped streams and test instrumentation.
type Runtime struct {
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	DiscoveryCalls int
	Played         []string
	SetVolumes     []string
}

func (r *Runtime) out() io.Writer {
	if r != nil && r.Stdout != nil {
		return r.Stdout
	}
	return os.Stdout
}

func (r *Runtime) errOut() io.Writer {
	if r != nil && r.Stderr != nil {
		return r.Stderr
	}
	return os.Stderr
}

// Options represents parsed global CLI options and the invocation runtime.
type Options struct {
	Runtime        *Runtime
	Players        []string
	IgnorePlayers  []string
	AllPlayers     bool
	Format         string
	Follow         bool
	FollowInterval time.Duration
	Copy           bool
}

func (o *Options) out() io.Writer {
	if o != nil {
		return o.Runtime.out()
	}
	return os.Stdout
}

func (o *Options) errOut() io.Writer {
	if o != nil {
		return o.Runtime.errOut()
	}
	return os.Stderr
}

// SelectedPlayers represents resolved player targets.
type SelectedPlayers struct {
	Instances []string
}

// HandleEarlyRootFlags short-circuits root-level immediate actions before subcommand execution and player discovery.
func HandleEarlyRootFlags(rt *Runtime, internalClipboardOwner bool, v bool, templateHelp bool, listAll bool) error {
	if internalClipboardOwner {
		fmt.Fprintln(rt.out(), "clipboard-owner:started")
		return &cmd.ErrExitCode{Code: 0}
	}
	if v {
		fmt.Fprintln(rt.out(), "Version: dev\nCommit: none\nDate: unknown")
		return &cmd.ErrExitCode{Code: 0}
	}
	if templateHelp {
		fmt.Fprintln(rt.out(), "Format strings use standard Go `text/template` syntax.")
		return &cmd.ErrExitCode{Code: 0}
	}
	if listAll {
		if rt != nil {
			rt.DiscoveryCalls++
		}
		fmt.Fprintln(rt.out(), "mock")
		return &cmd.ErrExitCode{Code: 0}
	}
	return nil
}

// ProvideOptions builds Options from root flags and validates root-only constraints.
func ProvideOptions(rt *Runtime, player []string, ignorePlayer []string, allPlayers bool, format string, follow bool, followInterval time.Duration, copyOutput bool) (*Options, error) {
	if follow && copyOutput {
		fmt.Fprintln(rt.errOut(), "error: --follow and --copy cannot be used together")
		return nil, &cmd.ErrExitCode{Code: 2}
	}
	if followInterval <= 0 {
		followInterval = time.Second
	}
	return &Options{
		Runtime:        rt,
		Players:        player,
		IgnorePlayers:  ignorePlayer,
		AllPlayers:     allPlayers,
		Format:         format,
		Follow:         follow,
		FollowInterval: followInterval,
		Copy:           copyOutput,
	}, nil
}

// ProvideSelectedPlayers lazily discovers/selects players only when a selected command asks for *SelectedPlayers.
func ProvideSelectedPlayers(rt *Runtime, opts *Options) (*SelectedPlayers, error) {
	if len(opts.Players) > 0 {
		var out []string
		ignore := map[string]struct{}{}
		for _, item := range opts.IgnorePlayers {
			for _, part := range strings.Split(item, ",") {
				if p := strings.TrimSpace(part); p != "" {
					ignore[p] = struct{}{}
				}
			}
		}
		for _, item := range opts.Players {
			for _, part := range strings.Split(item, ",") {
				p := strings.TrimSpace(part)
				if p == "" {
					continue
				}
				if _, skip := ignore[p]; skip {
					continue
				}
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			fmt.Fprintln(rt.errOut(), "no players selected; use --player or --all-players")
			return nil, &cmd.ErrExitCode{Code: 2}
		}
		return &SelectedPlayers{Instances: out}, nil
	}
	if rt != nil {
		rt.DiscoveryCalls++
	}
	fmt.Fprintln(rt.errOut(), "no players selected; use --player or --all-players")
	return nil, &cmd.ErrExitCode{Code: 2}
}

// Root is a subcommand `goplayerctl-proof` -- Proof CLI for go-subcommand v0.0.38.
// Requires: HandleEarlyRootFlags, ProvideOptions, ProvideSelectedPlayers
//
// Flags:
//
//	player: -p --player Target player instances
//	ignorePlayer: -i --ignore-player Player instances to ignore
//	allPlayers: -a --all-players Target all available players
//	listAll: -l --list-all List available players
//	format: -f --format Output format template
//	follow: -F --follow Follow output updates
//	copyOutput: --copy Copy output to clipboard
//	followInterval: --follow-interval (default: 1s) Follow polling interval
//	templateHelp: --template-help Print template help and exit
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
	copyOutput bool,
	followInterval time.Duration,
	templateHelp bool,
	v bool,
	internalClipboardOwner bool,
	Runtime *Runtime,
) error {
	return cmd.ErrPrintHelp
}

// Status is a subcommand `goplayerctl-proof status` -- Get playback status.
func Status(opts *Options, sel func() (*SelectedPlayers, error)) error {
	players, err := sel()
	if err != nil {
		return err
	}
	for _, inst := range players.Instances {
		if opts.AllPlayers {
			fmt.Fprintf(opts.out(), "%s Playing (follow=%v fmt=%q copy=%v)\n", inst, opts.Follow, opts.Format, opts.Copy)
		} else {
			fmt.Fprintf(opts.out(), "Playing (inst=%s follow=%v fmt=%q copy=%v)\n", inst, opts.Follow, opts.Format, opts.Copy)
		}
	}
	return nil
}

// Metadata is a subcommand `goplayerctl-proof metadata` -- Query metadata.
//
// Flags:
//
//	key: @1 (optional) Metadata key
func Metadata(key string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	players, err := sel()
	if err != nil {
		return err
	}
	for _, inst := range players.Instances {
		fmt.Fprintf(opts.out(), "metadata inst=%s key=%q fmt=%q\n", inst, key, opts.Format)
	}
	return nil
}

// Play is a subcommand `goplayerctl-proof play` -- Command player to play.
func Play(opts *Options, sel func() (*SelectedPlayers, error)) error {
	if opts.Follow {
		fmt.Fprintln(opts.errOut(), "--follow is only supported for status, metadata, format, album, artist, title, and track")
		return &cmd.ErrExitCode{Code: 2}
	}
	players, err := sel()
	if err != nil {
		return err
	}
	for _, inst := range players.Instances {
		if opts.Runtime != nil {
			opts.Runtime.Played = append(opts.Runtime.Played, inst)
		}
		fmt.Fprintf(opts.out(), "play:%s\n", inst)
	}
	return nil
}

func validateVolumeOperand(args []string) (string, error) {
	if len(args) > 1 {
		return "", fmt.Errorf("unexpected arguments: %s", strings.Join(args[1:], " "))
	}
	if len(args) == 0 {
		return "", nil
	}
	raw := args[0]
	// Reject flag-like unknown tokens (--bogus, -z, -az, ++x) rather than misinterpreting them as operands.
	if strings.HasPrefix(raw, "--") || strings.HasPrefix(raw, "++") {
		return "", fmt.Errorf("unknown flag: %s", raw)
	}
	if len(raw) >= 2 && (raw[0] == '-' || raw[0] == '+') {
		numPart := raw[1:]
		if _, err := strconv.ParseFloat(numPart, 64); err != nil {
			if (raw[1] >= 'a' && raw[1] <= 'z') || (raw[1] >= 'A' && raw[1] <= 'Z') {
				return "", fmt.Errorf("unknown flag: %s", raw)
			}
			return "INVALID:" + raw, nil
		}
	}
	return raw, nil
}

// Volume is a subcommand `goplayerctl-proof volume` -- Print or set volume.
//
// Flags:
//
//	args: (unmatched) Optional volume level or signed offset
func Volume(args []string, opts *Options, sel func() (*SelectedPlayers, error)) error {
	if opts.Follow {
		fmt.Fprintln(opts.errOut(), "--follow is only supported for status, metadata, format, album, artist, title, and track")
		return &cmd.ErrExitCode{Code: 2}
	}
	// Validate operand BEFORE lazily resolving SelectedPlayers so invalid flags never touch D-Bus.
	val, err := validateVolumeOperand(args)
	if err != nil {
		fmt.Fprintln(opts.errOut(), err.Error())
		return &cmd.ErrExitCode{Code: 2}
	}
	players, err := sel()
	if err != nil {
		return err
	}
	if strings.HasPrefix(val, "INVALID:") {
		fmt.Fprintln(opts.errOut(), "invalid volume level")
		return &cmd.ErrExitCode{Code: 1}
	}
	for _, inst := range players.Instances {
		if opts.Runtime != nil {
			opts.Runtime.SetVolumes = append(opts.Runtime.SetVolumes, inst+":"+val)
		}
		fmt.Fprintf(opts.out(), "volume:%s=%s\n", inst, val)
	}
	return nil
}

// Daemon is a subcommand `goplayerctl-proof daemon` -- Run playerctld daemon.
//
// Flags:
//
//	once: --once Refresh once and exit
//	refreshInterval: --refresh-interval (default: 2s) Refresh interval
func Daemon(once bool, refreshInterval time.Duration, opts *Options) error {
	if opts.Copy {
		fmt.Fprintln(opts.errOut(), "error: --copy is not supported for daemon")
		return &cmd.ErrExitCode{Code: 2}
	}
	fmt.Fprintf(opts.out(), "daemon once=%v interval=%s\n", once, refreshInterval)
	return nil
}
