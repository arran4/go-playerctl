package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/arran4/go-playerctl/internal/cli"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

func TestRunValidationAndVersion(t *testing.T) {
	var out, errOut bytes.Buffer

	code := run([]string{"--version"}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), "goplayerctl") {
		t.Fatalf("version failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()

	code = run([]string{"version"}, &out, &errOut)
	if code != 0 || out.Len() == 0 {
		t.Fatalf("version command failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	orig := cli.NewPlayer
	origManager := cli.NewPlayerManager
	defer func() { cli.NewPlayer = orig; cli.NewPlayerManager = origManager }()
	cli.NewPlayer = func(instance string, source playerctl.Source) (*playerctl.Player, error) {
		return &playerctl.Player{}, nil
	}
	cli.NewPlayerManager = func(source playerctl.Source) (*playerctl.PlayerManager, error) {
		return &playerctl.PlayerManager{}, nil
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"status"}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "no players selected") {
		t.Fatalf("missing player check failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"--player", "vlc", "nope"}, &out, &errOut)
	// go-subcommand v0.0.35 exits 1 on ErrUsage (see #479 / #83).
	if code != 1 || !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("unknown command check failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"--template-help"}, &out, &errOut)
	if code != 0 || !strings.Contains(out.String(), "Format strings use standard Go `text/template` syntax.") {
		t.Fatalf("template help failed: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestRunConnectionFailure(t *testing.T) {
	orig := cli.NewPlayer
	defer func() { cli.NewPlayer = orig }()

	cli.NewPlayer = func(instance string, source playerctl.Source) (*playerctl.Player, error) {
		return nil, errors.New("connect failed")
	}

	var out, errOut bytes.Buffer
	code := run([]string{"--player", "vlc", "status"}, &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "failed to connect") {
		t.Fatalf("expected connection failure path: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

func TestSelectInstances(t *testing.T) {
	origManager := cli.NewPlayerManager
	defer func() { cli.NewPlayerManager = origManager }()
	cli.NewPlayerManager = func(source playerctl.Source) (*playerctl.PlayerManager, error) {
		m := &playerctl.PlayerManager{}
		return m, nil
	}

	got := selectInstances([]string{"vlc, spotify"}, []string{"spotify"}, false, false)
	if len(got) != 1 || got[0] != "vlc" {
		t.Fatalf("selectInstances mismatch: %#v", got)
	}
}

func TestRunListAll(t *testing.T) {
	origManager := cli.NewPlayerManager
	defer func() { cli.NewPlayerManager = origManager }()
	cli.NewPlayerManager = func(source playerctl.Source) (*playerctl.PlayerManager, error) {
		m := &playerctl.PlayerManager{}
		return m, nil
	}
	var out, errOut bytes.Buffer
	code := run([]string{"--list-all"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("expected success list-all code=%d err=%q", code, errOut.String())
	}
}

func TestRunFollowValidation(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"--player", "vlc", "--follow", "play"}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "only supported") {
		t.Fatalf("follow validation failed code=%d err=%q", code, errOut.String())
	}

	out.Reset()
	errOut.Reset()
	code = run([]string{"--player", "vlc", "--follow", "--copy", "status"}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "cannot be used together") {
		t.Fatalf("follow+copy validation failed code=%d err=%q", code, errOut.String())
	}
}

func TestRunFlagParsing(t *testing.T) {
	orig := cli.NewPlayer
	defer func() { cli.NewPlayer = orig }()

	cli.NewPlayer = func(instance string, source playerctl.Source) (*playerctl.Player, error) {
		return nil, errors.New("dummy connect failed")
	}

	var out, errOut bytes.Buffer
	// Check that we can parse metadata command followed by flags
	code := run([]string{"metadata", "--format", "{{ artist }}", "--player", "dummy"}, &out, &errOut)

	// Should fail with connect failed, not invalid flag or missing player
	if code != 1 || !strings.Contains(errOut.String(), "dummy connect failed") {
		t.Fatalf("expected connect failure but got code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
}

type fakeFollowExecutor struct {
	iter  int
	limit int
	cmd   string
	inst  string
	opts  cliOptions
	vals  []string
}

func (f *fakeFollowExecutor) Query(cmd, instance string, opts cliOptions) (string, error) {
	f.cmd = cmd
	f.inst = instance
	f.opts = opts

	if len(f.vals) > 0 {
		idx := f.iter % len(f.vals)
		return f.vals[idx], nil
	}
	return "status_ok", nil
}

func (f *fakeFollowExecutor) Wait() bool {
	f.iter++
	return f.iter < f.limit
}

func TestRunFollowContinuesPastOldDeadline(t *testing.T) {
	var out, errOut bytes.Buffer
	fakeExec := &fakeFollowExecutor{
		limit: 6, // Go beyond the old 3 limit
		vals:  []string{"Playing", "Playing", "Paused", "Paused", "Playing"},
	}

	// This should run 6 iterations and exit cleanly based on Wait() returning false
	code := run([]string{"--player", "dummy", "--follow", "status"}, &out, &errOut, fakeExec)

	if code != 0 {
		t.Fatalf("expected follow to exit with 0, got %d. stderr: %s", code, errOut.String())
	}
	if fakeExec.iter != 6 {
		t.Fatalf("expected 6 iterations, got %d", fakeExec.iter)
	}

	if fakeExec.cmd != "status" {
		t.Fatalf("expected command to be 'status', got %q", fakeExec.cmd)
	}
	if fakeExec.inst != "dummy" {
		t.Fatalf("expected instance to be 'dummy', got %q", fakeExec.inst)
	}

	outStr := out.String()
	// Since we deduplicate, we expect "Playing\nPaused\nPlaying\n"
	expected := "Playing\nPaused\nPlaying\n"
	if outStr != expected {
		t.Fatalf("expected output %q, got %q", expected, outStr)
	}
}
