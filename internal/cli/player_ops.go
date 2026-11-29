package cli

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/arran4/go-playerctl/cmd"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

//go:embed template_help.tmpl
var templateHelp string

func programName() string {
	progName := "goplayerctl"
	if len(os.Args) > 0 {
		progName = os.Args[0]
		if idx := strings.LastIndexByte(progName, '/'); idx >= 0 {
			progName = progName[idx+1:]
		} else if idx := strings.LastIndexByte(progName, '\\'); idx >= 0 {
			progName = progName[idx+1:]
		}
	}
	if strings.Contains(progName, "test") {
		progName = "goplayerctl"
	}
	return progName
}

func printTemplateHelp(stdout io.Writer) {
	tmpl, err := template.New("help").Parse(templateHelp)
	if err != nil {
		fmt.Fprintf(stdout, "Error parsing template help: %v\n", err)
		return
	}
	if err := tmpl.Execute(stdout, map[string]string{"ProgramName": programName()}); err != nil {
		fmt.Fprintf(stdout, "Error executing template help: %v\n", err)
	}
}

func executeWithCopy(opts *Options, fn func(rendered io.Writer) int) error {
	var rendered strings.Builder
	code := fn(&rendered)
	_, _ = io.WriteString(opts.out(), rendered.String())
	if code != 0 {
		return &cmd.ErrExitCode{Code: code}
	}
	if opts.CLI.CopyFlag {
		if err := CopyToClipboard(rendered.String()); err != nil {
			fmt.Fprintf(opts.errOut(), "go-playerctl: failed to copy output to clipboard: %v\n", err)
			return &cmd.ErrExitCode{Code: 1}
		}
	}
	return nil
}

func runPlayerAction(command string, opts *Options, sel func() (*SelectedPlayers, error), args ...string) error {
	players, err := sel()
	if err != nil {
		return err
	}
	cliOpts := opts.CLI
	cliOpts.Args = args
	return executeWithCopy(opts, func(rendered io.Writer) int {
		code := 0
		for _, instance := range players.Instances {
			commandCode := RenderCommand(command, instance, rendered, opts.errOut(), cliOpts, args)
			if commandCode != 0 {
				code = commandCode
				if !cliOpts.AllPlayers {
					break
				}
			}
		}
		return code
	})
}

func runMetadataQuery(command string, opts *Options, sel func() (*SelectedPlayers, error), cliOpts CLIOptions) error {
	players, err := sel()
	if err != nil {
		return err
	}
	if cliOpts.Follow {
		var execArg []any
		if opts.Runtime != nil && opts.Runtime.FollowExecutor != nil {
			execArg = append(execArg, opts.Runtime.FollowExecutor)
		}
		code := followCommand(command, players.Instances, opts.out(), opts.errOut(), cliOpts, execArg...)
		if code != 0 {
			return &cmd.ErrExitCode{Code: code}
		}
		return nil
	}
	return executeWithCopy(opts, func(rendered io.Writer) int {
		code := 0
		for _, instance := range players.Instances {
			commandCode := RenderCommand(command, instance, rendered, opts.errOut(), cliOpts, cliOpts.Args)
			if commandCode != 0 {
				code = commandCode
				if !cliOpts.AllPlayers {
					break
				}
			}
		}
		return code
	})
}

func renderPlayerCommand(command, instance string, stdout, stderr io.Writer, opts CLIOptions, args []string) int {
	p, err := NewPlayer(instance, playerctl.SourceDBusSession)
	if err != nil {
		fmt.Fprintf(stderr, "failed to connect player %q: %v\n", instance, err)
		return 1
	}
	defer p.Close()
	return runCommand(command, p, stdout, stderr, opts, args)
}

func playerURL(instance string) (string, error) {
	p, err := NewPlayer(instance, playerctl.SourceDBusSession)
	if err != nil {
		return "", err
	}
	defer p.Close()
	meta, err := p.Metadata()
	if err != nil {
		return "", err
	}
	variant, ok := meta["xesam:url"]
	if !ok || variant.Value() == nil {
		return "", nil
	}
	url, _ := variant.Value().(string)
	return url, nil
}

func renderURLs(instances []string, stdout, stderr io.Writer, allPlayers, explicit bool) int {
	found := false
	type lookupFailure struct {
		instance string
		err      error
	}
	var failures []lookupFailure
	for _, instance := range instances {
		url, err := LookupURL(instance)
		if err != nil {
			failures = append(failures, lookupFailure{instance: instance, err: err})
			if allPlayers {
				fmt.Fprintf(stderr, "failed to query URL for player %q: %v\n", instance, err)
			}
			continue
		}
		if url == "" {
			if allPlayers {
				fmt.Fprintf(stderr, "player %q does not expose xesam:url\n", instance)
			}
			continue
		}
		found = true
		if allPlayers {
			fmt.Fprintf(stdout, "%s %s\n", instance, url)
			continue
		}
		fmt.Fprintln(stdout, url)
		return 0
	}
	if found {
		return 0
	}
	if !allPlayers && len(failures) > 0 {
		for _, failure := range failures {
			fmt.Fprintf(stderr, "failed to query URL for player %q: %v\n", failure.instance, failure.err)
		}
		return 1
	}
	if explicit {
		fmt.Fprintln(stderr, "error: selected player(s) do not expose xesam:url")
	} else {
		fmt.Fprintln(stderr, "go-playerctl: no MPRIS player exposes xesam:url")
	}
	return 1
}

type realFollowExecutor struct {
	tick *time.Ticker
}

func (r *realFollowExecutor) Query(command, instance string, opts CLIOptions) (string, error) {
	p, err := NewPlayer(instance, playerctl.SourceDBusSession)
	if err != nil {
		return "", err
	}
	defer p.Close()
	return QueryOutput(command, p, opts)
}

func (r *realFollowExecutor) Wait() bool {
	if r.tick != nil {
		<-r.tick.C
	}
	return true
}

func followCommand(command string, instances []string, stdout, stderr io.Writer, opts CLIOptions, ops ...any) int {
	var executor FollowExecutor
	for _, op := range ops {
		if ex, ok := op.(FollowExecutor); ok {
			executor = ex
		}
	}

	if executor == nil {
		if opts.FollowTick <= 0 {
			opts.FollowTick = time.Second
		}
		realExec := &realFollowExecutor{
			tick: time.NewTicker(opts.FollowTick),
		}
		defer realExec.tick.Stop()
		executor = realExec
	}

	last := map[string]string{}
	for {
		for _, instance := range instances {
			line, err := executor.Query(command, instance, opts)
			if err != nil {
				continue
			}
			if line != last[instance] {
				if opts.AllPlayers {
					fmt.Fprintf(stdout, "%s %s\n", instance, line)
				} else {
					fmt.Fprintln(stdout, line)
				}
				last[instance] = line
			}
		}
		if !executor.Wait() {
			break
		}
	}
	return 0
}

// SelectInstances selects player instances from explicit flags or D-Bus discovery.
func SelectInstances(playerArg, ignoreArg []string, allPlayers bool, keepAllRanked bool) []string {
	ignore := map[string]struct{}{}
	for _, arg := range ignoreArg {
		for v := range strings.SplitSeq(arg, ",") {
			v = strings.TrimSpace(v)
			if v != "" {
				ignore[v] = struct{}{}
			}
		}
	}

	if len(playerArg) > 0 {
		var instances []string
		for _, arg := range playerArg {
			for v := range strings.SplitSeq(arg, ",") {
				v = strings.TrimSpace(v)
				if v == "" {
					continue
				}
				if _, skip := ignore[v]; skip {
					continue
				}
				instances = append(instances, v)
			}
		}
		return instances
	}

	type playerInfo struct {
		instance string
		status   playerctl.PlaybackStatus
	}
	var infos []playerInfo

	instances, err := DiscoverPlayers()
	if err != nil {
		return nil
	}
	for _, instance := range instances {
		if _, skip := ignore[instance]; skip {
			continue
		}
		status := playerctl.PlaybackStatusStopped
		if s, err := LookupStatus(instance); err == nil {
			status = s
		}
		infos = append(infos, playerInfo{instance: instance, status: status})
	}

	sort.SliceStable(infos, func(i, j int) bool {
		weight := func(status playerctl.PlaybackStatus) int {
			if status == playerctl.PlaybackStatusPlaying {
				return 0
			}
			if status == playerctl.PlaybackStatusPaused {
				return 1
			}
			return 2
		}
		return weight(infos[i].status) < weight(infos[j].status)
	})

	if allPlayers || keepAllRanked {
		var out []string
		for _, info := range infos {
			out = append(out, info.instance)
		}
		return out
	}

	if len(infos) > 0 {
		return []string{infos[0].instance}
	}

	return nil
}

func discoveredPlayerInstances() ([]string, error) {
	manager, err := NewPlayerManager(playerctl.SourceNone)
	if err != nil {
		return nil, err
	}
	instances := make([]string, 0, len(manager.PlayerNames()))
	for _, name := range manager.PlayerNames() {
		instances = append(instances, name.Instance)
	}
	return instances, nil
}

func playerStatus(instance string) (playerctl.PlaybackStatus, error) {
	p, err := NewPlayer(instance, playerctl.SourceDBusSession)
	if err != nil {
		return playerctl.PlaybackStatusStopped, err
	}
	defer p.Close()
	return p.PlaybackStatus()
}

// QueryOutput formats a status or metadata query for a player.
func QueryOutput(command string, p *playerctl.Player, opts CLIOptions) (string, error) {
	ctx := map[string]any{"player": p.Instance()}

	switch command {
	case "status":
		status, err := p.PlaybackStatus()
		if err != nil {
			return "", err
		}
		ctx["status"] = status.String()
	case "metadata":
		meta, err := p.Metadata()
		if err != nil {
			return "", err
		}
		for k, v := range meta {
			if v.Value() != nil {
				ctx[k] = fmt.Sprintf("%v", v.Value())
				if strings.Contains(k, ":") {
					ctx[strings.ReplaceAll(k, ":", "_")] = fmt.Sprintf("%v", v.Value())
				}
			}
		}

		title := playerctl.ExtractTitle(meta)
		artist := playerctl.ExtractArtist(meta)
		album := playerctl.ExtractAlbum(meta)

		ctx["title"], ctx["artist"], ctx["album"] = title, artist, album
	}

	if _, ok := ctx["status"]; !ok {
		if status, err := p.PlaybackStatus(); err == nil {
			ctx["status"] = status.String()
		}
	}
	if loopStatus, err := p.LoopStatus(); err == nil {
		ctx["loopStatus"] = loopStatus.String()
	}
	if shuffle, err := p.Shuffle(); err == nil {
		ctx["shuffle"] = fmt.Sprintf("%v", shuffle)
	}
	if volume, err := p.Volume(); err == nil {
		ctx["volume"] = fmt.Sprintf("%f", volume)
	}
	if position, err := p.Position(); err == nil {
		ctx["position"] = fmt.Sprintf("%d", position)
	}
	if rate, err := p.Rate(); err == nil {
		ctx["rate"] = fmt.Sprintf("%f", rate)
	}

	if activePlaylist, err := p.ActivePlaylist(); err == nil && activePlaylist.Valid {
		ctx["activePlaylistName"] = activePlaylist.Playlist.Name
		ctx["activePlaylistId"] = string(activePlaylist.Playlist.Id)
	}
	if playlistCount, err := p.PlaylistCount(); err == nil {
		ctx["playlistCount"] = fmt.Sprintf("%d", playlistCount)
		if playlistCount > 0 {
			if pls, err := p.GetPlaylists(0, playlistCount, "Alphabetical", false); err == nil {
				var playlists []map[string]string
				for _, pl := range pls {
					playlists = append(playlists, map[string]string{
						"id":   string(pl.Id),
						"name": pl.Name,
						"icon": pl.Icon,
					})
				}
				ctx["playlists"] = playlists
			}
		}
	}
	if hasTrackList, err := p.HasTrackList(); err == nil && hasTrackList {
		if tracks, err := p.Tracks(); err == nil {
			ctx["trackCount"] = fmt.Sprintf("%d", len(tracks))
			if len(tracks) > 0 {
				var tracklist []map[string]string
				if metas, err := p.GetTracksMetadata(tracks); err == nil {
					for i, meta := range metas {
						trackCtx := make(map[string]string)
						trackCtx["id"] = string(tracks[i])
						for k, v := range meta {
							if v.Value() != nil {
								trackCtx[k] = fmt.Sprintf("%v", v.Value())
								if strings.Contains(k, ":") {
									trackCtx[strings.ReplaceAll(k, ":", "_")] = fmt.Sprintf("%v", v.Value())
								}
							}
						}
						trackCtx["title"] = playerctl.ExtractTitle(meta)
						trackCtx["artist"] = playerctl.ExtractArtist(meta)
						trackCtx["album"] = playerctl.ExtractAlbum(meta)
						tracklist = append(tracklist, trackCtx)
					}
				}
				ctx["tracklist"] = tracklist
			}
		}
	}

	if opts.Format == "" {
		if command == "status" {
			if s, ok := ctx["status"].(string); ok {
				return s, nil
			}
			return "", nil
		}

		if command == "metadata" && len(opts.Args) > 0 {
			key := opts.Args[0]
			if v, ok := ctx[key].(string); ok {
				return v, nil
			}
			if strings.Contains(key, ":") {
				replaced := strings.ReplaceAll(key, ":", "_")
				if v, ok := ctx[replaced].(string); ok {
					return v, nil
				}
			}
			return "", nil
		}

		if t, ok := ctx["title"].(string); ok {
			return t, nil
		}
		return "", nil
	}
	f, err := playerctl.NewFormatter(opts.Format)
	if err != nil {
		return "", err
	}
	return f.Expand(ctx)
}

func runCommand(command string, p *playerctl.Player, stdout, stderr io.Writer, opts CLIOptions, remainingArgs []string) int {
	write := func(v string) {
		if opts.AllPlayers {
			fmt.Fprintf(stdout, "%s %s\n", p.Instance(), v)
			return
		}
		fmt.Fprintln(stdout, v)
	}
	switch command {
	case "play":
		if err := p.Play(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "pause":
		if err := p.Pause(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "play-pause", "playpause":
		if err := p.PlayPause(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "stop":
		if err := p.Stop(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "next":
		if err := p.Next(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "previous":
		if err := p.Previous(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "playing":
		meta, err := p.Metadata()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		title := playerctl.ExtractTitle(meta)
		artist := playerctl.ExtractArtist(meta)
		album := playerctl.ExtractAlbum(meta)

		if title == "" {
			title = "Unknown Track"
		}
		if artist == "" {
			artist = "Unknown Artist"
		}
		if album == "" {
			album = "Unknown Album"
		}

		var length int64
		if v, ok := meta["mpris:length"]; ok {
			switch t := v.Value().(type) {
			case int64:
				length = t
			case uint64:
				length = int64(t)
			case int32:
				length = int64(t)
			case float64:
				length = int64(t)
			}
		}

		position, _ := p.Position()

		var playedStr, remainingStr string
		var percent int

		if length > 0 {
			if position > length {
				position = length
			} else if position < 0 {
				position = 0
			}
			percent = int((float64(position) / float64(length)) * 100)

			playedSec := position / 1000000
			remSec := (length - position) / 1000000

			playedStr = fmt.Sprintf("%02d:%02d", playedSec/60, playedSec%60)
			remainingStr = fmt.Sprintf("%02d:%02d", remSec/60, remSec%60)
		} else {
			playedStr = "--:--"
			remainingStr = "--:--"
		}

		line := fmt.Sprintf("%s - %s - %s - %d%% - %s/%s", artist, album, title, percent, playedStr, remainingStr)

		cols := 80
		if colsStr := os.Getenv("COLUMNS"); colsStr != "" {
			if c, err := strconv.Atoi(colsStr); err == nil && c > 0 {
				cols = c
			}
		}
		rLine := []rune(line)
		if len(rLine) > cols {
			baseLen := len([]rune(fmt.Sprintf(" -  -  - %d%% - %s/%s", percent, playedStr, remainingStr)))
			if baseLen < cols {
				avail := cols - baseLen

				rArtist := []rune(artist)
				rAlbum := []rune(album)
				rTitle := []rune(title)

				aLen := len(rArtist)
				alLen := len(rAlbum)
				tLen := len(rTitle)

				for aLen+alLen+tLen > avail && (aLen > 0 || alLen > 0 || tLen > 0) {
					if aLen >= alLen && aLen >= tLen && aLen > 0 {
						aLen--
					} else if alLen >= aLen && alLen >= tLen && alLen > 0 {
						alLen--
					} else if tLen > 0 {
						tLen--
					}
				}

				if aLen < len(rArtist) {
					if aLen > 0 {
						artist = string(rArtist[:aLen-1]) + "…"
					} else {
						artist = ""
					}
				}
				if alLen < len(rAlbum) {
					if alLen > 0 {
						album = string(rAlbum[:alLen-1]) + "…"
					} else {
						album = ""
					}
				}
				if tLen < len(rTitle) {
					if tLen > 0 {
						title = string(rTitle[:tLen-1]) + "…"
					} else {
						title = ""
					}
				}

				line = fmt.Sprintf("%s - %s - %s - %d%% - %s/%s", artist, album, title, percent, playedStr, remainingStr)
				rLine = []rune(line)
				if len(rLine) > cols {
					line = string(rLine[:cols-1]) + "…"
				}
			} else {
				line = string(rLine[:cols-1]) + "…"
			}
		}

		write(line)
	case "status", "metadata":
		line, err := QueryOutput(command, p, opts)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		write(line)
	case "loop":
		if len(remainingArgs) > 0 && remainingArgs[0] != "" {
			status, ok := playerctl.ParseLoopStatus(remainingArgs[0])
			if !ok {
				fmt.Fprintln(stderr, "invalid loop status")
				return 1
			}
			oldStatus, err := p.LoopStatus()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if err := p.SetLoopStatus(status); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			write(fmt.Sprintf("Loop status was %s and is now %s", oldStatus.String(), status.String()))
		} else {
			status, err := p.LoopStatus()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			write(status.String())
		}
	case "shuffle":
		if len(remainingArgs) > 0 && remainingArgs[0] != "" {
			arg := strings.ToLower(remainingArgs[0])
			var enable bool
			switch arg {
			case "on", "true", "1":
				enable = true
			case "off", "false", "0":
				enable = false
			case "toggle":
				current, err := p.Shuffle()
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
				enable = !current
			default:
				fmt.Fprintln(stderr, "invalid shuffle status")
				return 1
			}
			if err := p.SetShuffle(enable); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else {
			status, err := p.Shuffle()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if status {
				write("On")
			} else {
				write("Off")
			}
		}
	case "volume":
		if len(remainingArgs) > 0 && remainingArgs[0] != "" {
			var vol float64
			var err error
			arg := remainingArgs[0]
			relative := false
			isMinus := false
			if strings.HasPrefix(arg, "+") {
				relative = true
				arg = arg[1:]
			} else if strings.HasPrefix(arg, "-") {
				relative = true
				isMinus = true
				arg = arg[1:]
			}
			_, err = fmt.Sscanf(arg, "%f", &vol)
			if err != nil {
				fmt.Fprintln(stderr, "invalid volume level")
				return 1
			}
			if relative {
				current, err := p.Volume()
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
				if isMinus {
					vol = current - vol
				} else {
					vol = current + vol
				}
			}
			if vol < 0 {
				vol = 0
			} else if vol > 1.0 {
				vol = 1.0
			}
			if err := p.SetVolume(vol); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else {
			vol, err := p.Volume()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			write(fmt.Sprintf("%f", vol))
		}
	case "position":
		if len(remainingArgs) > 0 && remainingArgs[0] != "" {
			var pos float64
			var err error
			arg := remainingArgs[0]
			relative := false
			isMinus := false
			if strings.HasPrefix(arg, "+") {
				relative = true
				arg = arg[1:]
			} else if strings.HasPrefix(arg, "-") {
				relative = true
				isMinus = true
				arg = arg[1:]
			}

			duration, parseErr := time.ParseDuration(arg + "s")
			if parseErr != nil {
				_, err = fmt.Sscanf(arg, "%f", &pos)
				if err != nil {
					fmt.Fprintln(stderr, "invalid position offset")
					return 1
				}
				duration = time.Duration(pos * float64(time.Second))
			}

			offsetMicro := duration.Microseconds()

			if relative {
				current, err := p.Position()
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
				if isMinus {
					offsetMicro = current - offsetMicro
				} else {
					offsetMicro = current + offsetMicro
				}
			} else if isMinus {
				offsetMicro = -offsetMicro
			}

			if offsetMicro < 0 {
				offsetMicro = 0
			}

			if relative {
				var seekOffset int64
				if isMinus {
					seekOffset = -duration.Microseconds()
				} else {
					seekOffset = duration.Microseconds()
				}
				if _, err := p.Seek(seekOffset, 0); err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
			} else {
				trackID, err := p.GetTrackID()
				if err != nil || trackID == "" {
					fmt.Fprintln(stderr, "could not determine track id for absolute seek")
					return 1
				}
				if err := p.SetPosition(trackID, offsetMicro); err != nil {
					fmt.Fprintln(stderr, err)
					return 1
				}
			}

		} else {
			pos, err := p.Position()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			write(fmt.Sprintf("%f", float64(pos)/1000000.0))
		}
	case "open":
		if len(remainingArgs) == 0 || remainingArgs[0] == "" {
			fmt.Fprintln(stderr, "missing URI for open command")
			return 1
		}
		if err := p.OpenUri(remainingArgs[0]); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case "rate":
		if len(remainingArgs) > 0 && remainingArgs[0] != "" {
			var rate float64
			_, err := fmt.Sscanf(remainingArgs[0], "%f", &rate)
			if err != nil {
				fmt.Fprintln(stderr, "invalid rate level")
				return 1
			}
			if err := p.SetRate(rate); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else {
			rate, err := p.Rate()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			write(fmt.Sprintf("%f", rate))
		}
	case "playlist":
		active, err := p.ActivePlaylist()
		if err != nil {
			fmt.Fprintln(stderr, "player does not support playlists or error fetching:", err)
			return 1
		}
		if active.Valid {
			write(fmt.Sprintf("Active: %s (Id: %s)", active.Playlist.Name, active.Playlist.Id))
		} else {
			write("Active: None")
		}

		count, _ := p.PlaylistCount()
		write(fmt.Sprintf("Total Playlists: %d", count))

		if count > 0 {
			playlists, err := p.GetPlaylists(0, count, "Alphabetical", false)
			if err == nil {
				for i, pl := range playlists {
					write(fmt.Sprintf("  %d: %s (Id: %s)", i, pl.Name, pl.Id))
				}
			}
		}
	case "tracklist":
		hasTrackList, err := p.HasTrackList()
		if err != nil || !hasTrackList {
			fmt.Fprintln(stderr, "player does not support tracklists")
			return 1
		}

		tracks, err := p.Tracks()
		if err != nil {
			fmt.Fprintln(stderr, "error fetching tracks:", err)
			return 1
		}
		write(fmt.Sprintf("Total Tracks: %d", len(tracks)))

		if len(tracks) > 0 {
			metas, err := p.GetTracksMetadata(tracks)
			if err == nil {
				for i, meta := range metas {
					title := playerctl.ExtractTitle(meta)
					artist := playerctl.ExtractArtist(meta)
					if title == "" {
						title = string(tracks[i])
					}
					write(fmt.Sprintf("  %d: %s - %s", i, artist, title))
				}
			}
		}
	}
	return 0
}
