package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/arran4/go-playerctl/cmd"
	"github.com/arran4/go-playerctl/pkg/playerctl"
	"github.com/godbus/dbus/v5"
)

var (
	ConnectSessionDB = dbus.ConnectSessionBus
)

const (
	DaemonServiceName = "org.mpris.MediaPlayer2.playerctld"
	servicePath       = "/org/mpris/MediaPlayer2"
	serviceIface      = "com.github.altdesktop.playerctld"
)

// RunDaemon executes the playerctld daemon loop or one-shot discovery.
func RunDaemon(once bool, interval time.Duration, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d, err := NewDaemon(interval)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "daemon init failed: %v\n", err)
		return 1
	}
	if once {
		if err := d.refreshAndPrint(stdout); err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if err := d.ExportService(); err != nil {
		_, _ = fmt.Fprintf(stderr, "dbus export failed: %v\n", err)
		return 1
	}
	if err := d.Run(ctx, stdout); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// Daemon tracks active players and serves com.github.altdesktop.playerctld over D-Bus.
type DaemonState struct {
	manager  *playerctl.PlayerManager
	interval time.Duration

	mu               sync.Mutex
	players          []string
	active           string
	lastActivityUnix int64
	conn             *dbus.Conn
}

// NewDaemon initializes a DaemonState with a player manager and refresh interval.
func NewDaemon(interval time.Duration) (*DaemonState, error) {
	m, err := NewPlayerManager(playerctl.SourceNone)
	if err != nil {
		return nil, err
	}
	if interval <= 0 {
		interval = 2 * time.Second
	}
	return &DaemonState{manager: m, interval: interval}, nil
}

// ExportService registers the daemon bus name and D-Bus object.
func (d *DaemonState) ExportService() error {
	conn, err := ConnectSessionDB()
	if err != nil {
		return err
	}
	reply, err := conn.RequestName(DaemonServiceName, dbus.NameFlagDoNotQueue)
	if err != nil {
		_ = conn.Close()
		return err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		return fmt.Errorf("name already owned")
	}
	d.conn = conn
	return conn.Export(d, dbus.ObjectPath(servicePath), serviceIface)
}

func (d *DaemonState) refreshAndPrint(w io.Writer) error {
	if err := d.manager.Refresh(); err != nil {
		return err
	}
	playerNames := d.manager.PlayerNames()
	names := make([]string, 0, len(playerNames))
	for _, n := range playerNames {
		names = append(names, n.Instance)
		_, _ = fmt.Fprintln(w, n.Instance)
	}
	d.mu.Lock()
	d.players = names
	if len(names) > 0 {
		d.active = names[0]
	}
	d.lastActivityUnix = time.Now().Unix()
	d.mu.Unlock()
	return nil
}

// Run polls players on the daemon interval until ctx is cancelled.
func (d *DaemonState) Run(ctx context.Context, w io.Writer) error {
	t := time.NewTicker(d.interval)
	defer t.Stop()
	defer func() {
		if d.conn != nil {
			_ = d.conn.Close()
		}
	}()
	if err := d.refreshAndPrint(w); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			if err := d.refreshAndPrint(w); err != nil {
				return err
			}
		}
	}
}

// Shift rotates active player order.
func (d *DaemonState) Shift() *dbus.Error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.players) <= 1 {
		return nil
	}
	if d.conn != nil {
		_ = d.conn.Emit(dbus.ObjectPath(servicePath), serviceIface+".ActivePlayerChangeBegin")
	}
	first := d.players[0]
	d.players = append(d.players[1:], first)
	d.active = d.players[0]
	d.lastActivityUnix = time.Now().Unix()
	if d.conn != nil {
		_ = d.conn.Emit(dbus.ObjectPath(servicePath), serviceIface+".ActivePlayerChangeEnd")
	}
	return nil
}

// Unshift moves last player to the front.
func (d *DaemonState) Unshift() *dbus.Error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.players) <= 1 {
		return nil
	}
	if d.conn != nil {
		_ = d.conn.Emit(dbus.ObjectPath(servicePath), serviceIface+".ActivePlayerChangeBegin")
	}
	last := d.players[len(d.players)-1]
	d.players = append([]string{last}, d.players[:len(d.players)-1]...)
	d.active = d.players[0]
	d.lastActivityUnix = time.Now().Unix()
	if d.conn != nil {
		_ = d.conn.Emit(dbus.ObjectPath(servicePath), serviceIface+".ActivePlayerChangeEnd")
	}
	return nil
}

// PlayerNames exposes current player ordering.
func (d *DaemonState) PlayerNames() ([]string, *dbus.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, len(d.players))
	copy(out, d.players)
	return out, nil
}

// ActivePlayer exposes active player tracking data.
func (d *DaemonState) ActivePlayer() (string, int64, *dbus.Error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.active, d.lastActivityUnix, nil
}

func parseLegacyDaemonFlags(extra []string, once bool, refreshInterval time.Duration, versionFlag bool, stderr io.Writer) (bool, time.Duration, bool, error) {
	if len(extra) == 0 {
		return once, refreshInterval, versionFlag, nil
	}
	fs := flag.NewFlagSet("playerctld", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&versionFlag, "version", versionFlag, "print version")
	fs.BoolVar(&versionFlag, "v", versionFlag, "print version")
	fs.BoolVar(&once, "once", once, "refresh players once and print order")
	fs.DurationVar(&refreshInterval, "refresh-interval", refreshInterval, "refresh interval")
	if err := fs.Parse(extra); err != nil {
		return false, 0, false, &cmd.ErrExitCode{Code: 2}
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return false, 0, false, &cmd.ErrExitCode{Code: 2}
	}
	return once, refreshInterval, versionFlag, nil
}
