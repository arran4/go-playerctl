package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/arran4/go-playerctl/pkg/playerctl"
)

func TestDaemonInitFailure(t *testing.T) {
	orig := NewPlayerManager
	defer func() { NewPlayerManager = orig }()

	NewPlayerManager = func(source playerctl.Source) (*playerctl.PlayerManager, error) { return nil, errors.New("boom") }
	var out, errOut bytes.Buffer
	if code := RunDaemon(true, 2*time.Second, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "daemon init failed") {
		t.Fatalf("expected init failure code=1: got %d err=%q", code, errOut.String())
	}
}

func TestDaemonShiftUnshift(t *testing.T) {
	d := &DaemonState{players: []string{"a", "b", "c"}}
	_ = d.Shift()
	n, _ := d.PlayerNames()
	if strings.Join(n, ",") != "b,c,a" {
		t.Fatalf("shift got %v", n)
	}
	_ = d.Unshift()
	n, _ = d.PlayerNames()
	if strings.Join(n, ",") != "a,b,c" {
		t.Fatalf("unshift got %v", n)
	}
}

func TestDaemonActivePlayerTracking(t *testing.T) {
	d := &DaemonState{players: []string{"x", "y"}, active: "x", lastActivityUnix: 1}
	_ = d.Shift()
	active, ts, _ := d.ActivePlayer()
	if active != "y" || ts <= 1 {
		t.Fatalf("unexpected active tracking: %s %d", active, ts)
	}
}

func TestDaemonConcurrentShiftUnshift(t *testing.T) {
	d := &DaemonState{players: []string{"a", "b", "c", "d"}, active: "a", lastActivityUnix: 1}
	done := make(chan struct{})
	go func() {
		for range 200 {
			_ = d.Shift()
		}
		done <- struct{}{}
	}()
	go func() {
		for range 200 {
			_ = d.Unshift()
		}
		done <- struct{}{}
	}()
	<-done
	<-done
	n, _ := d.PlayerNames()
	if len(n) != 4 {
		t.Fatalf("unexpected player list size after concurrent operations: %d", len(n))
	}
}
