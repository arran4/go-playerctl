package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/arran4/go-playerctl/cmd"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

var (
	buildMu      sync.RWMutex
	buildVersion = "dev"
	buildCommit  = "none"
	buildDate    = "unknown"
)

// SetBuildInfo configures the application version metadata injected by package main.
func SetBuildInfo(version, commit, date string) {
	buildMu.Lock()
	defer buildMu.Unlock()
	if version != "" {
		buildVersion = version
	}
	if commit != "" {
		buildCommit = commit
	}
	if date != "" {
		buildDate = date
	}
}

func currentBuildInfo() (string, string, string) {
	buildMu.RLock()
	defer buildMu.RUnlock()
	return buildVersion, buildCommit, buildDate
}

// FollowExecutor executes one follow polling cycle and controls loop continuation.
type FollowExecutor interface {
	Query(cmd, instance string, opts CLIOptions) (string, error)
	Wait() bool
}

// Runtime carries invocation-scoped streams and optional test overrides.
type Runtime struct {
	Stdin          io.Reader
	Stdout         io.Writer
	Stderr         io.Writer
	FollowExecutor FollowExecutor
}

func (r *Runtime) in() io.Reader {
	if r != nil && r.Stdin != nil {
		return r.Stdin
	}
	return os.Stdin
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

// CLIOptions holds resolved per-invocation CLI options.
type CLIOptions struct {
	Format     string
	Follow     bool
	FollowTick time.Duration
	AllPlayers bool
	Indent     string
	TUIScheme  string
	JSON       bool
	CopyFlag   bool
	Args       []string
}

// Options carries parsed root options together with the invocation runtime.
type Options struct {
	Runtime       *Runtime
	Players       []string
	IgnorePlayers []string
	CLI           CLIOptions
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

// SelectedPlayers contains ordered target player instances for standard commands.
type SelectedPlayers struct {
	Instances []string
}

// RankedPlayers contains ordered target player instances for commands that rank all players.
type RankedPlayers struct {
	Instances []string
}

var (
	NewPlayer        = playerctl.NewPlayer
	NewPlayerManager = playerctl.NewPlayerManager
	SelectPlayers    = SelectInstances
	RenderCommand    = renderPlayerCommand
	RenderDump       = runDump
	LookupURL        = playerURL
	DiscoverPlayers  = discoveredPlayerInstances
	LookupStatus     = playerStatus
)

// ProvideOptions validates and packages root flags into Options.
func ProvideOptions(
	rt *Runtime,
	player []string,
	ignorePlayer []string,
	allPlayers bool,
	format string,
	follow bool,
	followInterval string,
	indent string,
	tuiScheme string,
	jsonFlag bool,
	copyFlag bool,
) (*Options, error) {
	tick := time.Second
	if followInterval != "" {
		var err error
		tick, err = time.ParseDuration(followInterval)
		if err != nil {
			return nil, &cmd.UsageError{
				CommandPath: "goplayerctl",
				Flag:        "follow-interval",
				Kind:        cmd.UsageInvalidValue,
				Err:         err,
				Message:     fmt.Sprintf("invalid value %q for flag -follow-interval: %v", followInterval, err),
			}
		}
	}
	if tuiScheme == "" {
		tuiScheme = "arrow"
	}
	return &Options{
		Runtime:       rt,
		Players:       player,
		IgnorePlayers: ignorePlayer,
		CLI: CLIOptions{
			Format:     format,
			Follow:     follow,
			FollowTick: tick,
			AllPlayers: allPlayers,
			Indent:     indent,
			TUIScheme:  tuiScheme,
			JSON:       jsonFlag,
			CopyFlag:   copyFlag,
		},
	}, nil
}

// HandleEarlyRootFlags handles root-level short-circuit flags before subcommand guards and player discovery.
func HandleEarlyRootFlags(opts *Options, internalClipboardOwner bool, versionFlag bool, templateHelp bool, listAll bool) error {
	if internalClipboardOwner {
		code := runClipboardOwnerFromRuntime(opts.Runtime)
		return &cmd.ErrExitCode{Code: code}
	}
	if versionFlag {
		v, c, d := currentBuildInfo()
		fmt.Fprintf(opts.out(), "goplayerctl %s (commit: %s, date: %s)\n", v, c, d)
		return &cmd.ErrExitCode{Code: 0}
	}
	if templateHelp {
		printTemplateHelp(opts.out())
		return &cmd.ErrExitCode{Code: 0}
	}
	if listAll {
		manager, err := NewPlayerManager(playerctl.SourceNone)
		if err != nil {
			fmt.Fprintf(opts.errOut(), "failed to list players: %v\n", err)
			return &cmd.ErrExitCode{Code: 1}
		}
		for _, name := range manager.PlayerNames() {
			fmt.Fprintln(opts.out(), name.Instance)
		}
		return &cmd.ErrExitCode{Code: 0}
	}
	return nil
}

func resolvePlayers(opts *Options, keepAllRanked bool) ([]string, error) {
	instances := SelectPlayers(opts.Players, opts.IgnorePlayers, opts.CLI.AllPlayers, keepAllRanked)
	if len(instances) == 0 {
		fmt.Fprintln(opts.errOut(), "no players selected; use --player or --all-players")
		return nil, &cmd.ErrExitCode{Code: 2}
	}
	return instances, nil
}

// ProvideSelectedPlayers resolves standard target players lazily on demand.
func ProvideSelectedPlayers(opts *Options) (*SelectedPlayers, error) {
	instances, err := resolvePlayers(opts, false)
	if err != nil {
		return nil, err
	}
	return &SelectedPlayers{Instances: instances}, nil
}

// ProvideRankedPlayers resolves ranked target players lazily on demand for url.
func ProvideRankedPlayers(opts *Options) (*RankedPlayers, error) {
	instances, err := resolvePlayers(opts, true)
	if err != nil {
		return nil, err
	}
	return &RankedPlayers{Instances: instances}, nil
}

// RejectFollowAndCopy forbids combining --follow and --copy.
func RejectFollowAndCopy(opts *Options) error {
	if opts.CLI.Follow && opts.CLI.CopyFlag {
		fmt.Fprintln(opts.errOut(), "error: --follow and --copy cannot be used together")
		return &cmd.ErrExitCode{Code: 2}
	}
	return nil
}

// RejectFollow forbids --follow on commands that do not support follow mode.
func RejectFollow(opts *Options) error {
	if opts.CLI.Follow {
		fmt.Fprintln(opts.errOut(), "--follow is only supported for status, metadata, format, album, artist, title, and track")
		return &cmd.ErrExitCode{Code: 2}
	}
	return nil
}

// RejectCopyDaemon forbids --copy on daemon.
func RejectCopyDaemon(opts *Options) error {
	if opts.CLI.CopyFlag {
		fmt.Fprintln(opts.errOut(), "error: --copy is not supported for daemon")
		return &cmd.ErrExitCode{Code: 2}
	}
	return nil
}

// RejectCopyMock forbids --copy on mock.
func RejectCopyMock(opts *Options) error {
	if opts.CLI.CopyFlag {
		fmt.Fprintln(opts.errOut(), "error: --copy is not supported for mock")
		return &cmd.ErrExitCode{Code: 2}
	}
	return nil
}

// RejectCopyTUI forbids --copy on tui.
func RejectCopyTUI(opts *Options) error {
	if opts.CLI.CopyFlag {
		fmt.Fprintln(opts.errOut(), "error: --copy is not supported for tui")
		return &cmd.ErrExitCode{Code: 2}
	}
	return nil
}

func validateSignedOperand(args []string) (string, error) {
	if len(args) > 1 {
		return "", fmt.Errorf("unexpected arguments: %s", strings.Join(args[1:], " "))
	}
	if len(args) == 0 {
		return "", nil
	}
	raw := args[0]
	if strings.HasPrefix(raw, "--") || strings.HasPrefix(raw, "++") {
		return "", fmt.Errorf("unknown flag: %s", raw)
	}
	if len(raw) >= 2 && (raw[0] == '-' || raw[0] == '+') {
		numPart := raw[1:]
		if _, err := strconv.ParseFloat(numPart, 64); err != nil {
			if (raw[1] >= 'a' && raw[1] <= 'z') || (raw[1] >= 'A' && raw[1] <= 'Z') {
				return "", fmt.Errorf("unknown flag: %s", raw)
			}
		}
	}
	return raw, nil
}
