package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arran4/go-playerctl/internal/cli"
	"github.com/arran4/go-playerctl/pkg/playerctl"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

func TestBaselineCommandsWithMockDBus(t *testing.T) {
	_, mock := setupTestDBus(t)

	// Add xesam:url and xesam:trackNumber to mock metadata so url & track commands succeed.
	mock.Props.SetMust("org.mpris.MediaPlayer2.Player", "Metadata", map[string]dbus.Variant{
		"mpris:trackid":     dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/Track1")),
		"mpris:length":      dbus.MakeVariant(int64(180_000_000)),
		"xesam:title":       dbus.MakeVariant("Mock Title"),
		"xesam:artist":      dbus.MakeVariant([]string{"Mock Artist"}),
		"xesam:album":       dbus.MakeVariant("Mock Album"),
		"xesam:trackNumber": dbus.MakeVariant(int32(7)),
		"xesam:url":         dbus.MakeVariant("https://example.test/track/7"),
	})
	mock.Props.SetMust("org.mpris.MediaPlayer2.Player", "Position", int64(30_000_000))

	t.Run("PlaybackControls", func(t *testing.T) {
		for _, tc := range []struct {
			args       []string
			wantStatus string
		}{
			{[]string{"--player", "mock", "pause"}, "Paused"},
			{[]string{"--player", "mock", "play"}, "Playing"},
			{[]string{"--player", "mock", "play-pause"}, "Paused"},
			{[]string{"--player", "mock", "playpause"}, "Playing"},
			{[]string{"--player", "mock", "stop"}, "Stopped"},
			{[]string{"--player", "mock", "play"}, "Playing"},
			{[]string{"--player", "mock", "next"}, "Playing"},
			{[]string{"--player", "mock", "previous"}, "Playing"},
		} {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("%v: code=%d stdout=%q stderr=%q", tc.args, code, stdout.String(), stderr.String())
			}
			stdout.Reset()
			stderr.Reset()
			if sc := run([]string{"--player", "mock", "status"}, &stdout, &stderr); sc != 0 || strings.TrimSpace(stdout.String()) != tc.wantStatus {
				t.Fatalf("after %v status=%q (code=%d err=%q) want=%q", tc.args, stdout.String(), sc, stderr.String(), tc.wantStatus)
			}
		}
	})

	t.Run("MetadataAliasesAndKeys", func(t *testing.T) {
		cases := []struct {
			args []string
			want string
		}{
			{[]string{"--player", "mock", "metadata"}, "Mock Title\n"},
			{[]string{"--player", "mock", "metadata", "xesam:title"}, "Mock Title\n"},
			{[]string{"--player", "mock", "metadata", "xesam_title"}, "Mock Title\n"},
			{[]string{"--player", "mock", "metadata", "xesam:nonexistent"}, "\n"},
			{[]string{"--player", "mock", "album"}, "Mock Album\n"},
			{[]string{"--player", "mock", "artist"}, "Mock Artist\n"},
			{[]string{"--player", "mock", "title"}, "Mock Title\n"},
			{[]string{"--player", "mock", "track"}, "7\n"},
			{[]string{"--player", "mock", "format", "{{.artist}} - {{.title}}"}, "Mock Artist - Mock Title\n"},
			{[]string{"--player", "mock", "format", "--", "- {{.title}}"}, "- Mock Title\n"},
			{[]string{"--player", "mock", "url"}, "https://example.test/track/7\n"},
			{[]string{"--player", "mock", "-f", "{{uc .status}}|{{lc .album}}|{{default .missing \"fallback\"}}|{{trunc .title 4}}|{{add 2 3}}|{{sub 5 2}}", "metadata"}, "PLAYING|mock album|fallback|Moc…|5|3\n"},
		}
		for _, tc := range cases {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != 0 || stdout.String() != tc.want || stderr.Len() != 0 {
				t.Fatalf("%v: code=%d stdout=%q want=%q stderr=%q", tc.args, code, stdout.String(), tc.want, stderr.String())
			}
		}

		// format missing template string -> exit 2
		var stdout, stderr bytes.Buffer
		code := run([]string{"--player", "mock", "format"}, &stdout, &stderr)
		if code != 2 || !strings.Contains(stderr.String(), "format command requires a template string") {
			t.Fatalf("format missing arg: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("PlayingOneLinerAndTruncation", func(t *testing.T) {
		t.Setenv("COLUMNS", "80")
		var stdout, stderr bytes.Buffer
		code := run([]string{"--player", "mock", "playing"}, &stdout, &stderr)
		if code != 0 || stdout.String() != "Mock Artist - Mock Album - Mock Title - 16% - 00:30/02:30\n" {
			t.Fatalf("playing: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		t.Setenv("COLUMNS", "35")
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"--player", "mock", "playing"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("playing truncated: code=%d stderr=%q", code, stderr.String())
		}
		line := strings.TrimSuffix(stdout.String(), "\n")
		if len([]rune(line)) > 35 || !strings.Contains(line, "…") {
			t.Fatalf("expected truncated line <= 35 runes with ellipsis, got %q (len=%d)", line, len([]rune(line)))
		}
	})

	t.Run("LoopAndShuffle", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--player", "mock", "loop"}, &stdout, &stderr); code != 0 || stdout.String() != "None\n" {
			t.Fatalf("loop query: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := run([]string{"--player", "mock", "loop", "Playlist"}, &stdout, &stderr); code != 0 || stdout.String() != "Loop status was None and is now Playlist\n" {
			t.Fatalf("loop set: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := run([]string{"--player", "mock", "loop", "bogus"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "invalid loop status") {
			t.Fatalf("loop invalid: code=%d stderr=%q", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "shuffle"}, &stdout, &stderr); code != 0 || stdout.String() != "Off\n" {
			t.Fatalf("shuffle query: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		for _, tc := range []struct {
			arg  string
			want string
		}{
			{"On", "On\n"},
			{"Off", "Off\n"},
			{"Toggle", "On\n"},
			{"false", "Off\n"},
			{"1", "On\n"},
			{"0", "Off\n"},
		} {
			stdout.Reset()
			stderr.Reset()
			if code := run([]string{"--player", "mock", "shuffle", tc.arg}, &stdout, &stderr); code != 0 {
				t.Fatalf("shuffle %s: code=%d stderr=%q", tc.arg, code, stderr.String())
			}
			if code := run([]string{"--player", "mock", "shuffle"}, &stdout, &stderr); code != 0 || stdout.String() != tc.want {
				t.Fatalf("shuffle after %s: code=%d stdout=%q want=%q", tc.arg, code, stdout.String(), tc.want)
			}
		}
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "shuffle", "nope"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "invalid shuffle status") {
			t.Fatalf("shuffle invalid: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("VolumeSignedAndUnsignedOperands", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--player", "mock", "volume", "0.5"}, &stdout, &stderr); code != 0 {
			t.Fatalf("volume 0.5: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "0.500000\n" {
			t.Fatalf("volume query: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		stdout.Reset()
		if code := run([]string{"--player", "mock", "volume", "+0.2"}, &stdout, &stderr); code != 0 {
			t.Fatalf("volume +0.2: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "0.700000\n" {
			t.Fatalf("volume after +0.2: code=%d stdout=%q", code, stdout.String())
		}

		// Additive improvement (#83): unescaped negative operand "-0.1" is now accepted via plus-minus (unmatched).
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "volume", "-0.1"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("migrated raw negative volume: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "0.600000\n" {
			t.Fatalf("volume after -0.1: code=%d stdout=%q", code, stdout.String())
		}

		// Double-dash escaped negative operand also works.
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "volume", "--", "-0.1"}, &stdout, &stderr); code != 0 {
			t.Fatalf("volume -- -0.1: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "0.500000\n" {
			t.Fatalf("volume after -- -0.1: code=%d stdout=%q", code, stdout.String())
		}

		// Interspersed flag after negative signed operand also works.
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"volume", "-0.1", "--player", "mock"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("volume -0.1 --player mock: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "0.400000\n" {
			t.Fatalf("volume after -0.1 --player mock: code=%d stdout=%q", code, stdout.String())
		}

		// Clamping at 1.0 and 0.0
		stdout.Reset()
		if code := run([]string{"--player", "mock", "volume", "2.5"}, &stdout, &stderr); code != 0 {
			t.Fatalf("volume 2.5: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "volume"}, &stdout, &stderr); code != 0 || stdout.String() != "1.000000\n" {
			t.Fatalf("volume clamped upper: stdout=%q", stdout.String())
		}

		stdout.Reset()
		if code := run([]string{"--player", "mock", "volume", "notanumber"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "invalid volume level") {
			t.Fatalf("volume invalid: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("PositionAndRateAndOpen", func(t *testing.T) {
		// Register a separate session-bus connection whose Seek(int64) *dbus.Error matches MPRIS D-Bus Seek(x).
		seekConn, err := dbus.ConnectSessionBus()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = seekConn.Close() }()
		if reply, err := seekConn.RequestName("org.mpris.MediaPlayer2.seekmock", dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("request seekmock failed: %v %v", err, reply)
		}
		seekObj := &seekableMockPlayer{}
		if err := seekConn.ExportWithMap(seekObj, map[string]string{"MPRISSeek": "Seek", "SetPosition": "SetPosition"}, "/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.Player"); err != nil {
			t.Fatal(err)
		}
		seekProps, err := prop.Export(seekConn, "/org/mpris/MediaPlayer2", map[string]map[string]*prop.Prop{
			"org.mpris.MediaPlayer2.Player": {
				"PlaybackStatus": {Value: "Playing", Writable: false, Emit: prop.EmitTrue},
				"Position":       {Value: int64(30_000_000), Writable: false, Emit: prop.EmitFalse},
				"Metadata": {
					Value: map[string]dbus.Variant{
						"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/Track1")),
					},
					Writable: false,
					Emit:     prop.EmitTrue,
				},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		seekObj.props = seekProps

		var stdout, stderr bytes.Buffer
		if code := run([]string{"--player", "seekmock", "position"}, &stdout, &stderr); code != 0 || stdout.String() != "30.000000\n" {
			t.Fatalf("position query: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := run([]string{"--player", "seekmock", "position", "15"}, &stdout, &stderr); code != 0 {
			t.Fatalf("position 15: code=%d stderr=%q", code, stderr.String())
		}
		if got := seekObj.lastSetPos.Load(); got != 15_000_000 {
			t.Fatalf("expected SetPosition 15000000, got %d", got)
		}
		if code := run([]string{"--player", "seekmock", "position", "+10"}, &stdout, &stderr); code != 0 {
			t.Fatalf("position +10: code=%d stderr=%q", code, stderr.String())
		}
		if got := seekObj.lastSeek.Load(); got != 10_000_000 {
			t.Fatalf("expected Seek +10000000, got %d", got)
		}
		if code := run([]string{"--player", "seekmock", "position", "--", "-10"}, &stdout, &stderr); code != 0 {
			t.Fatalf("position -- -10: code=%d stderr=%q", code, stderr.String())
		}
		if got := seekObj.lastSeek.Load(); got != -10_000_000 {
			t.Fatalf("expected Seek -10000000, got %d", got)
		}
		// Additive improvement (#83): unescaped negative position "-10" is now accepted via plus-minus (unmatched).
		if code := run([]string{"--player", "seekmock", "position", "-10"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("migrated raw negative position: code=%d stderr=%q", code, stderr.String())
		}
		if got := seekObj.lastSeek.Load(); got != -10_000_000 {
			t.Fatalf("expected Seek -10000000 after -10, got %d", got)
		}
		stderr.Reset()
		if code := run([]string{"--player", "seekmock", "position", "bad"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "invalid position offset") {
			t.Fatalf("position invalid: code=%d stderr=%q", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "rate"}, &stdout, &stderr); code != 0 || stdout.String() != "1.000000\n" {
			t.Fatalf("rate query: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := run([]string{"--player", "mock", "rate", "1.5"}, &stdout, &stderr); code != 0 {
			t.Fatalf("rate set: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "rate"}, &stdout, &stderr); code != 0 || stdout.String() != "1.500000\n" {
			t.Fatalf("rate after set: code=%d stdout=%q", code, stdout.String())
		}
		stderr.Reset()
		if code := run([]string{"--player", "mock", "rate", "bad"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "invalid rate level") {
			t.Fatalf("rate invalid: code=%d stderr=%q", code, stderr.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "open", "https://example.test/stream.ogg"}, &stdout, &stderr); code != 0 {
			t.Fatalf("open: code=%d stderr=%q", code, stderr.String())
		}
		if code := run([]string{"--player", "mock", "open"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "missing URI for open command") {
			t.Fatalf("open missing uri: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("DumpAndDumpJSON", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--player", "mock", "dump"}, &stdout, &stderr); code != 0 {
			t.Fatalf("dump: code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "Player: mock (mock)") || !strings.Contains(stdout.String(), "Playback Status: Playing") {
			t.Fatalf("unexpected dump output: %q", stdout.String())
		}

		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "--indent", "  ", "dump-json"}, &stdout, &stderr); code != 0 {
			t.Fatalf("dump-json: code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "\n  \"name\": \"mock\"") {
			t.Fatalf("expected indented JSON object, got %q", stdout.String())
		}
		var obj map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &obj); err != nil {
			t.Fatalf("invalid dump-json output: %v (%q)", err, stdout.String())
		}

		// --all-players or multiple instances outputs a JSON array
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "--all-players", "--json", "dump"}, &stdout, &stderr); code != 0 {
			t.Fatalf("dump --json --all-players: code=%d stderr=%q", code, stderr.String())
		}
		var arr []map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &arr); err != nil || len(arr) != 1 {
			t.Fatalf("expected 1-element JSON array: err=%v out=%q", err, stdout.String())
		}
	})

	t.Run("PlaylistAndTracklistUnsupportedOnMock", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--player", "mock", "playlist"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "playlist") {
			t.Fatalf("playlist unsupported: code=%d stderr=%q", code, stderr.String())
		}
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"--player", "mock", "tracklist"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "tracklist") {
			t.Fatalf("tracklist unsupported: code=%d stderr=%q", code, stderr.String())
		}
	})

	t.Run("MultiPlayerAndFlagOrderingAndPartialFailure", func(t *testing.T) {
		// Use a separate D-Bus connection so faulty doesn't overwrite mock's object path on conn.
		faultyConn, err := dbus.ConnectSessionBus()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = faultyConn.Close() }()
		exportFaultyStatusPlayer(t, faultyConn)

		// Global flags after command and repeated/comma-separated -p and -i
		var stdout, stderr bytes.Buffer
		code := run([]string{"status", "-p", "mock,faulty", "-i", "faulty"}, &stdout, &stderr)
		if code != 0 || stdout.String() != "Playing\n" {
			t.Fatalf("trailing flags with ignore: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		// Partial failure under --all-players reports diagnostic and returns non-zero code 1
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"-a", "-p", "mock", "-p", "faulty", "status"}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stdout.String(), "mock Playing\n") || !strings.Contains(stderr.String(), "invalid playback status") {
			t.Fatalf("all-players partial failure: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}

		// Multi-player success with repeated -p and -a
		stdout.Reset()
		stderr.Reset()
		code = run([]string{"-a", "-p", "mock", "-p", "faulty", "title"}, &stdout, &stderr)
		if code != 0 || stdout.String() != "mock Mock Title\nfaulty Faulty Track Title\n" {
			t.Fatalf("all-players multi-title: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("EarlyRootFlagsShortCircuitChildren", func(t *testing.T) {
		origManager := cli.NewPlayerManager
		// Limit discovery to session bus so tests run cleanly without a system bus socket.
		cli.NewPlayerManager = func(playerctl.Source) (*playerctl.PlayerManager, error) {
			return playerctl.NewPlayerManager(playerctl.SourceDBusSession)
		}
		t.Cleanup(func() {
			cli.NewPlayerManager = origManager
		})

		cases := []struct {
			name       string
			args       []string
			wantStdout string
		}{
			{"list-all before status", []string{"--list-all", "status"}, "mock\n"},
			{"list-all after status", []string{"status", "--list-all"}, "mock\n"},
			{"template-help before status", []string{"--template-help", "status"}, "Available Variables:"},
			{"template-help after status", []string{"status", "--template-help"}, "Available Variables:"},
			{"list-all before mutating pause", []string{"--player", "mock", "--list-all", "pause"}, "mock\n"},
			{"list-all after mutating pause", []string{"--player", "mock", "pause", "--list-all"}, "mock\n"},
			{"template-help before mutating pause", []string{"--player", "mock", "--template-help", "pause"}, "Available Variables:"},
			{"template-help after mutating pause", []string{"--player", "mock", "pause", "--template-help"}, "Available Variables:"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				if code := run([]string{"--player", "mock", "play"}, &stdout, &stderr); code != 0 {
					t.Fatalf("precondition play failed: code=%d stderr=%q", code, stderr.String())
				}
				stdout.Reset()
				stderr.Reset()

				code := run(tc.args, &stdout, &stderr)
				if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), tc.wantStdout) {
					t.Fatalf("%v: code=%d stdout=%q stderr=%q (want stdout containing %q)", tc.args, code, stdout.String(), stderr.String(), tc.wantStdout)
				}

				stdout.Reset()
				stderr.Reset()
				if statusCode := run([]string{"--player", "mock", "status"}, &stdout, &stderr); statusCode != 0 || stdout.String() != "Playing\n" {
					t.Fatalf("%v mutated player state: status code=%d stdout=%q stderr=%q", tc.args, statusCode, stdout.String(), stderr.String())
				}
			})
		}
	})
}

type seekableMockPlayer struct {
	props      *prop.Properties
	lastSeek   atomic.Int64
	lastSetPos atomic.Int64
}

func (m *seekableMockPlayer) MPRISSeek(offset int64) *dbus.Error {
	m.lastSeek.Store(offset)
	return nil
}

func (m *seekableMockPlayer) SetPosition(_ dbus.ObjectPath, position int64) *dbus.Error {
	m.lastSetPos.Store(position)
	return nil
}

type playlistTracklistMock struct {
	props *prop.Properties
}

func (m *playlistTracklistMock) GetPlaylists(index uint32, maxCount uint32, order string, reverse bool) ([]playerctl.Playlist, *dbus.Error) {
	return []playerctl.Playlist{
		{Id: "/pl/1", Name: "Favorites", Icon: "star"},
	}, nil
}

func (m *playlistTracklistMock) GetTracksMetadata(ids []dbus.ObjectPath) ([]map[string]dbus.Variant, *dbus.Error) {
	return []map[string]dbus.Variant{
		{
			"xesam:title":  dbus.MakeVariant("Track One"),
			"xesam:artist": dbus.MakeVariant([]string{"Artist One"}),
		},
	}, nil
}

func TestBaselinePlaylistAndTracklistSuccess(t *testing.T) {
	conn, _ := setupTestDBus(t)
	reply, err := conn.RequestName("org.mpris.MediaPlayer2.rich", dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request rich bus name failed: %v %v", err, reply)
	}
	rich := &playlistTracklistMock{}
	if err := conn.Export(rich, "/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.Playlists"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Export(rich, "/org/mpris/MediaPlayer2", "org.mpris.MediaPlayer2.TrackList"); err != nil {
		t.Fatal(err)
	}
	propsSpec := map[string]map[string]*prop.Prop{
		"org.mpris.MediaPlayer2": {
			"HasTrackList": {Value: true, Writable: false, Emit: prop.EmitTrue},
		},
		"org.mpris.MediaPlayer2.Playlists": {
			"PlaylistCount": {Value: uint32(1), Writable: false, Emit: prop.EmitTrue},
			"ActivePlaylist": {
				Value:    playerctl.ActivePlaylist{Valid: true, Playlist: playerctl.Playlist{Id: "/pl/1", Name: "Favorites"}},
				Writable: false,
				Emit:     prop.EmitTrue,
			},
		},
		"org.mpris.MediaPlayer2.TrackList": {
			"Tracks": {Value: []dbus.ObjectPath{"/tr/1"}, Writable: false, Emit: prop.EmitTrue},
		},
	}
	props, err := prop.Export(conn, "/org/mpris/MediaPlayer2", propsSpec)
	if err != nil {
		t.Fatal(err)
	}
	rich.props = props

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--player", "rich", "playlist"}, &stdout, &stderr); code != 0 {
		t.Fatalf("playlist: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Active: Favorites (Id: /pl/1)") || !strings.Contains(stdout.String(), "Total Playlists: 1") {
		t.Fatalf("unexpected playlist output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--player", "rich", "tracklist"}, &stdout, &stderr); code != 0 {
		t.Fatalf("tracklist: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Total Tracks: 1") || !strings.Contains(stdout.String(), "Artist One - Track One") {
		t.Fatalf("unexpected tracklist output: %q", stdout.String())
	}
}

func TestBaselineParsingHelpErrorsAndNoExtraDBus(t *testing.T) {
	origPlayer := cli.NewPlayer
	origManager := cli.NewPlayerManager
	defer func() {
		cli.NewPlayer = origPlayer
		cli.NewPlayerManager = origManager
	}()

	cli.NewPlayer = func(string, playerctl.Source) (*playerctl.Player, error) {
		t.Fatal("unexpected newPlayer call")
		return nil, errors.New("unexpected")
	}
	cli.NewPlayerManager = func(playerctl.Source) (*playerctl.PlayerManager, error) {
		t.Fatal("unexpected newPlayerManager call")
		return nil, errors.New("unexpected")
	}

	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		// Generated help/usage/version defaults (#479): bare, -h/--help, and help exit 0 with usage on stderr;
		// ErrUsage exits 1; all version forms output consistent "Version: ...".
		{"bare", nil, 0, "", "Usage: goplayerctl"},
		{"-h", []string{"-h"}, 0, "", "Usage: goplayerctl"},
		{"--help", []string{"--help"}, 0, "", "Usage: goplayerctl"},
		{"help", []string{"help"}, 0, "", "Usage: goplayerctl"},
		{"help status", []string{"help", "status"}, 0, "", "Usage: goplayerctl [flags...] status"},
		{"status -h", []string{"status", "-h"}, 0, "", "Usage: goplayerctl [flags...] status"},
		{"status --help", []string{"status", "--help"}, 0, "", "Usage: goplayerctl [flags...] status"},
		{"-v", []string{"-v"}, 0, "Version: ", ""},
		{"--version", []string{"--version"}, 0, "Version: ", ""},
		{"version", []string{"version"}, 0, "Version: ", ""},
		{"status --version", []string{"status", "--version"}, 0, "Version: ", ""},
		{"status -v", []string{"status", "-v"}, 0, "Version: ", ""},
		{"--version status", []string{"--version", "status"}, 0, "Version: ", ""},
		{"-v status", []string{"-v", "status"}, 0, "Version: ", ""},
		{"daemon --version", []string{"daemon", "--version"}, 0, "Version: ", ""},
		{"daemon -v", []string{"daemon", "-v"}, 0, "Version: ", ""},
		{"--version daemon", []string{"--version", "daemon"}, 0, "Version: ", ""},
		{"daemon -- --version", []string{"daemon", "--", "--version"}, 0, "Version: ", ""},
		{"daemon -- --bogus", []string{"daemon", "--", "--bogus"}, 2, "", "flag provided but not defined"},
		{"daemon --copy", []string{"daemon", "--copy"}, 2, "", "--copy is not supported for daemon"},
		{"--copy daemon", []string{"--copy", "daemon"}, 2, "", "--copy is not supported for daemon"},
		{"daemon --follow", []string{"daemon", "--follow"}, 2, "", "--follow is only supported"},
		{"--template-help", []string{"--template-help"}, 0, "Available Variables:", ""},
		{"--template-help status", []string{"--template-help", "status"}, 0, "Available Variables:", ""},
		{"status --template-help", []string{"status", "--template-help"}, 0, "Available Variables:", ""},
		{"--template-help pause", []string{"--template-help", "pause"}, 0, "Available Variables:", ""},
		{"pause --template-help", []string{"pause", "--template-help"}, 0, "Available Variables:", ""},
		{"-v pause", []string{"-v", "pause"}, 0, "Version: ", ""},
		{"pause -v", []string{"pause", "-v"}, 0, "Version: ", ""},
		{"status extra positional", []string{"status", "extra"}, 1, "", "expected at most 0 positional arguments"},
		{"unknown cmd", []string{"nope"}, 1, "", "unknown command: nope"},
		{"unknown flag", []string{"--bogus"}, 1, "", "unknown flag"},
		{"malformed interval", []string{"--follow-interval", "notaduration", "status"}, 1, "", "invalid value"},
		{"malformed interval with --version", []string{"--follow-interval", "notaduration", "--version"}, 1, "", "invalid value"},
		{"format unknown flag", []string{"format", "--bogus"}, 1, "", "unknown flag"},
		{"format trailing unknown flag", []string{"format", "{{.title}}", "--bogus"}, 1, "", "unknown flag"},
		// Strict unknown-flag rejection on (unmatched) signed commands without player discovery:
		{"volume unknown flag", []string{"volume", "--bogus"}, 2, "", "unknown flag"},
		{"volume unknown short flag", []string{"volume", "-z"}, 2, "", "unknown flag"},
		{"volume unknown cluster", []string{"volume", "-az"}, 2, "", "unknown flag"},
		{"position unknown flag", []string{"position", "--bogus"}, 2, "", "unknown flag"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("code=%d want=%d stdout=%q stderr=%q", code, tc.wantCode, stdout.String(), stderr.String())
			}
			if tc.wantStdout != "" && !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Fatalf("stdout=%q does not contain %q", stdout.String(), tc.wantStdout)
			}
			if tc.wantStdout == "" && stdout.Len() != 0 {
				t.Fatalf("expected empty stdout, got %q", stdout.String())
			}
			if tc.wantStderr != "" && !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Fatalf("stderr=%q does not contain %q", stderr.String(), tc.wantStderr)
			}
			if tc.wantStderr == "" && stderr.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", stderr.String())
			}
		})
	}
}

func TestBaselineDaemonDBusLifecycle(t *testing.T) {
	conn, _ := setupTestDBus(t)
	origConnect := cli.ConnectSessionDB
	origManager := cli.NewPlayerManager
	cli.ConnectSessionDB = func(opts ...dbus.ConnOption) (*dbus.Conn, error) {
		return dbus.ConnectSessionBus(opts...)
	}
	// Limit discovery to session bus so tests run cleanly without a system bus socket.
	cli.NewPlayerManager = func(playerctl.Source) (*playerctl.PlayerManager, error) {
		return playerctl.NewPlayerManager(playerctl.SourceDBusSession)
	}
	t.Cleanup(func() {
		cli.ConnectSessionDB = origConnect
		cli.NewPlayerManager = origManager
	})

	// Both baseline `daemon -- --once` and additive `daemon --once` work.
	var legacyOut, legacyErr bytes.Buffer
	if code := run([]string{"daemon", "--", "--once"}, &legacyOut, &legacyErr); code != 0 || !strings.Contains(legacyOut.String(), "mock") {
		t.Fatalf("daemon -- --once failed: code=%d out=%q err=%q", code, legacyOut.String(), legacyErr.String())
	}
	var onceOut, onceErr bytes.Buffer
	if code := run([]string{"daemon", "--once"}, &onceOut, &onceErr); code != 0 || !strings.Contains(onceOut.String(), "mock") {
		t.Fatalf("daemon --once failed: code=%d out=%q err=%q", code, onceOut.String(), onceErr.String())
	}

	d, err := cli.NewDaemon(20 * time.Millisecond)
	if err != nil {
		t.Fatalf("newDaemon: %v", err)
	}
	if err := d.ExportService(); err != nil {
		t.Fatalf("exportService: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- d.Run(ctx, &out)
	}()

	// Verify org.mpris.MediaPlayer2.playerctld is owned on the test bus.
	var names []string
	deadline := time.Now().Add(2 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		if err := conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names); err == nil {
			for _, n := range names {
				if n == cli.DaemonServiceName {
					found = true
					break
				}
			}
		}
		if found {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !found {
		cancel()
		if err := <-done; err != nil {
			t.Logf("daemon shutdown error after timeout: %v", err)
		}
		t.Fatalf("daemon did not register %s on D-Bus", cli.DaemonServiceName)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("daemon.run shutdown error: %v", err)
	}
}
