package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/arran4/go-playerctl/internal/cliproof"
)

func runProof(args []string) (stdout, stderr string, code int, rt *cliproof.Runtime) {
	var outBuf, errBuf bytes.Buffer
	rt = &cliproof.Runtime{
		Stdout: &outBuf,
		Stderr: &errBuf,
	}
	root, err := NewRootWithOptions("goplayerctl-proof", "dev", "none", "unknown", RootOptions{
		IO: CommandIO{
			Stdout: &outBuf,
			Stderr: &errBuf,
		},
		Runtime: rt,
	})
	if err == nil {
		err = root.Execute(args)
	}
	if err != nil {
		generatedRenderError(&errBuf, err)
	}
	code = generatedExitCode(err)
	return outBuf.String(), errBuf.String(), code, rt
}

func TestProofInheritedFlagsBeforeAndAfter(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"before", []string{"--player", "vlc", "status"}, "Playing (inst=vlc follow=false fmt=\"\" copy=false)\n"},
		{"after", []string{"status", "--player", "vlc"}, "Playing (inst=vlc follow=false fmt=\"\" copy=false)\n"},
		{"all-players-copy-before", []string{"-a", "-p", "vlc,mpv", "-i", "mpv", "--copy", "status"}, "vlc Playing (follow=false fmt=\"\" copy=true)\n"},
		{"all-players-after", []string{"status", "-a", "-p", "vlc,mpv", "-i", "mpv", "-F", "-f", "{{.title}}"}, "vlc Playing (follow=true fmt=\"{{.title}}\" copy=false)\n"},
		{"copy-after", []string{"status", "--player", "vlc", "--copy"}, "Playing (inst=vlc follow=false fmt=\"\" copy=true)\n"},
		{"metadata-positional-then-flags", []string{"metadata", "xesam:title", "--player", "vlc", "--format", "{{.title}}"}, "metadata inst=vlc key=\"xesam:title\" fmt=\"{{.title}}\"\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code, _ := runProof(tc.args)
			if code != 0 || stdout != tc.want || stderr != "" {
				t.Fatalf("code=%d stdout=%q want=%q stderr=%q", code, stdout, tc.want, stderr)
			}
		})
	}
}

func TestProofSignedOperandsAndStrictRejection(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"unsigned", []string{"--player", "vlc", "volume", "0.5"}, []string{"vlc:0.5"}},
		{"plus", []string{"--player", "vlc", "volume", "+0.1"}, []string{"vlc:+0.1"}},
		{"minus", []string{"--player", "vlc", "volume", "-0.1"}, []string{"vlc:-0.1"}},
		{"escaped-minus", []string{"--player", "vlc", "volume", "--", "-0.1"}, []string{"vlc:-0.1"}},
		{"minus-before-trailing-flag", []string{"volume", "-0.1", "--player", "vlc"}, []string{"vlc:-0.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code, rt := runProof(tc.args)
			if code != 0 || stderr != "" {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if !reflect.DeepEqual(rt.SetVolumes, tc.want) {
				t.Fatalf("SetVolumes=%#v want=%#v", rt.SetVolumes, tc.want)
			}
		})
	}

	// Strictly reject unknown flags without calling player discovery.
	for _, bad := range [][]string{
		{"volume", "--bogus"},
		{"volume", "-z"},
		{"volume", "-az"},
		{"volume", "0.5", "extra"},
	} {
		t.Run(strings.Join(bad, "_"), func(t *testing.T) {
			stdout, stderr, code, rt := runProof(bad)
			if code != 2 || stdout != "" || stderr == "" {
				t.Fatalf("%v: code=%d stdout=%q stderr=%q", bad, code, stdout, stderr)
			}
			if rt.DiscoveryCalls != 0 {
				t.Fatalf("expected 0 discovery calls, got %d", rt.DiscoveryCalls)
			}
		})
	}
}

func TestProofLazyRequiresSkipsUnnecessaryDiscovery(t *testing.T) {
	for _, tc := range []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"bare", nil, 0, "", "Usage: goplayerctl-proof"},
		{"-h", []string{"-h"}, 0, "", "Usage: goplayerctl-proof"},
		{"--help", []string{"--help"}, 0, "", "Usage: goplayerctl-proof"},
		{"help", []string{"help"}, 0, "", "Usage: goplayerctl-proof"},
		{"version", []string{"version"}, 0, "Version: dev", ""},
		{"--version", []string{"--version"}, 0, "Version: dev", ""},
		{"-v", []string{"-v"}, 0, "Version: dev", ""},
		{"status-version", []string{"status", "--version"}, 0, "Version: dev", ""},
		{"status-v", []string{"status", "-v"}, 0, "Version: dev", ""},
		{"--template-help", []string{"--template-help"}, 0, "Format strings", ""},
		{"--template-help-status", []string{"--template-help", "status"}, 0, "Format strings", ""},
		{"status---template-help", []string{"status", "--template-help"}, 0, "Format strings", ""},
		{"--template-help-play", []string{"--template-help", "play"}, 0, "Format strings", ""},
		{"play---template-help", []string{"play", "--template-help"}, 0, "Format strings", ""},
		{"--internal-clipboard-owner", []string{"--internal-clipboard-owner"}, 0, "clipboard-owner:started", ""},
		{"daemon-once", []string{"daemon", "--once"}, 0, "daemon once=true interval=2s", ""},
		{"daemon-version", []string{"daemon", "--version"}, 0, "Version: dev", ""},
		{"daemon-v", []string{"daemon", "-v"}, 0, "Version: dev", ""},
		{"daemon-copy-rejected", []string{"--copy", "daemon"}, 2, "", "--copy is not supported for daemon"},
		{"daemon-trailing-copy-rejected", []string{"daemon", "--copy"}, 2, "", "--copy is not supported for daemon"},
		{"follow-play-rejected", []string{"--player", "vlc", "--follow", "play"}, 2, "", "--follow is only supported"},
		{"follow-copy-rejected", []string{"--player", "vlc", "--follow", "--copy", "status"}, 2, "", "cannot be used together"},
		{"unknown-cmd", []string{"nope"}, 1, "", "unknown command: nope"},
		{"unknown-flag", []string{"--nope"}, 1, "", "unknown flag"},
		{"bad-interval", []string{"--follow-interval", "notaduration", "status"}, 1, "", "invalid duration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code, rt := runProof(tc.args)
			if code != tc.wantCode {
				t.Fatalf("code=%d want=%d stdout=%q stderr=%q", code, tc.wantCode, stdout, stderr)
			}
			if tc.wantStdout != "" && !strings.Contains(stdout, tc.wantStdout) {
				t.Fatalf("stdout=%q missing %q", stdout, tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr, tc.wantStderr) {
				t.Fatalf("stderr=%q missing %q", stderr, tc.wantStderr)
			}
			if rt.DiscoveryCalls != 0 {
				t.Fatalf("unexpected discovery call count %d for %v", rt.DiscoveryCalls, tc.args)
			}
		})
	}
}

func TestProofEarlyRootFlagsShortCircuitChildren(t *testing.T) {
	for _, tc := range []struct {
		name          string
		args          []string
		wantStdout    string
		wantDiscovery int
	}{
		{"--list-all status", []string{"--list-all", "status"}, "mock\n", 1},
		{"status --list-all", []string{"status", "--list-all"}, "mock\n", 1},
		{"--player vlc --list-all play", []string{"--player", "vlc", "--list-all", "play"}, "mock\n", 1},
		{"--player vlc play --list-all", []string{"--player", "vlc", "play", "--list-all"}, "mock\n", 1},
		{"--player vlc --template-help play", []string{"--player", "vlc", "--template-help", "play"}, "Format strings", 0},
		{"--player vlc play --template-help", []string{"--player", "vlc", "play", "--template-help"}, "Format strings", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code, rt := runProof(tc.args)
			if code != 0 || stderr != "" {
				t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if !strings.Contains(stdout, tc.wantStdout) {
				t.Fatalf("stdout=%q missing %q", stdout, tc.wantStdout)
			}
			if len(rt.Played) != 0 {
				t.Fatalf("expected child play not to execute, got Played=%#v", rt.Played)
			}
			if rt.DiscoveryCalls != tc.wantDiscovery {
				t.Fatalf("DiscoveryCalls=%d want=%d", rt.DiscoveryCalls, tc.wantDiscovery)
			}
		})
	}
}

func TestProofCompiledBinary(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "goplayerctl-proof")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build proof binary failed: %v\n%s", err, out)
	}

	out, err := exec.Command(bin, "volume", "-0.1", "--player", "vlc").CombinedOutput()
	if err != nil || string(out) != "volume:vlc=-0.1\n" {
		t.Fatalf("compiled proof volume failed: err=%v out=%q", err, string(out))
	}

	out, err = exec.Command(bin, "--internal-clipboard-owner").CombinedOutput()
	if err != nil || string(out) != "clipboard-owner:started\n" {
		t.Fatalf("compiled proof clipboard startup failed: err=%v out=%q", err, string(out))
	}
}
