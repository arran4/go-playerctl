package integration_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var builtBinary string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "goplayerctl-int-*")
	if err != nil {
		panic(err)
	}
	binName := "goplayerctl"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	builtBinary = filepath.Join(tmpDir, binName)
	buildCmd := exec.Command("go", "build", "-o", builtBinary, "./cmd/goplayerctl")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(tmpDir)
		panic("failed to build goplayerctl binary: " + err.Error() + "\n" + string(out))
	}

	code := m.Run()
	_ = os.RemoveAll(tmpDir)
	os.Exit(code)
}

func runCLI(t *testing.T, extraEnv []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(builtBinary, args...)
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("exec failed unexpectedly: %v", err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func TestPlayerctlVersionCommandIntegration(t *testing.T) {
	for _, args := range [][]string{
		{"--version"},
		{"-v"},
		{"status", "-v"},
		{"--version", "status"},
		{"daemon", "--version"},
		{"daemon", "--", "--version"},
	} {
		stdout, stderr, code := runCLI(t, nil, args...)
		if code != 0 || !strings.Contains(stdout, "goplayerctl") || stderr != "" {
			t.Fatalf("%v failed: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
	// Upstream go-subcommand #479: built-in `version` subcommand and plus-minus `--version` print "Version: ...".
	for _, args := range [][]string{{"version"}, {"status", "--version"}} {
		stdout, stderr, code := runCLI(t, nil, args...)
		if code != 0 || !strings.Contains(stdout, "Version:") || stderr != "" {
			t.Fatalf("%v failed: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestCLIHelp(t *testing.T) {
	// Upstream go-subcommand #479: -h/--help and `help` exit 0 and write usage to stderr.
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}} {
		stdout, stderr, code := runCLI(t, nil, args...)
		if code != 0 {
			t.Fatalf("expected exit 0 on %v, got %d (stdout=%q stderr=%q)", args, code, stdout, stderr)
		}
		if stdout != "" || !strings.Contains(stderr, "Usage:") || !strings.Contains(stderr, "--tui-scheme") {
			t.Fatalf("unexpected %v output: stdout=%q stderr=%q", args, stdout, stderr)
		}
	}
}

func TestPlayerctlMissingCommandIntegration(t *testing.T) {
	stdout, stderr, code := runCLI(t, nil)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "Usage: goplayerctl") {
		t.Fatalf("unexpected bare invocation: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestPlayerctlBaselineErrorsAndSignedOperandsIntegration(t *testing.T) {
	noBusEnv := []string{"DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent/dbus"}
	cases := []struct {
		name       string
		extraEnv   []string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"template-help", nil, []string{"--template-help"}, 0, "Available Variables:", ""},
		// Upstream go-subcommand #479: ErrUsage exits 1.
		{"unknown-cmd", nil, []string{"nope"}, 1, "", "unknown command: nope"},
		{"unknown-flag", nil, []string{"--bogus"}, 1, "", "unknown flag"},
		{"bad-interval", nil, []string{"--follow-interval", "notaduration", "status"}, 1, "", "invalid value"},
		{"format-missing-arg", nil, []string{"--player", "vlc", "format"}, 2, "", "format command requires a template string"},
		{"format-trailing-unknown-flag", nil, []string{"format", "{{.title}}", "--bogus"}, 1, "", "unknown flag"},
		{"daemon-legacy-unknown-flag", nil, []string{"daemon", "--", "--bogus"}, 2, "", "flag provided but not defined"},
		// Additive improvement (#83): unescaped negative operands pass validation and reach D-Bus player connection.
		{"raw-negative-volume", noBusEnv, []string{"--player", "vlc", "volume", "-0.1"}, 1, "", "failed to connect player"},
		{"raw-negative-position", noBusEnv, []string{"--player", "vlc", "position", "-10"}, 1, "", "failed to connect player"},
		{"volume-unknown-flag", nil, []string{"volume", "--bogus"}, 2, "", "unknown flag"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, tc.extraEnv, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("code=%d want=%d stdout=%q stderr=%q", code, tc.wantCode, stdout, stderr)
			}
			if tc.wantStdout != "" && !strings.Contains(stdout, tc.wantStdout) {
				t.Fatalf("stdout=%q missing %q", stdout, tc.wantStdout)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr, tc.wantStderr) {
				t.Fatalf("stderr=%q missing %q", stderr, tc.wantStderr)
			}
		})
	}
}

func TestPlayerctlDumpMissingPlayerIntegration(t *testing.T) {
	_, stderr, code := runCLI(t, []string{"DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent/dbus"}, "dump")
	if code != 2 || !strings.Contains(stderr, "no players selected") {
		t.Fatalf("unexpected missing player output: code=%d stderr=%q", code, stderr)
	}
}

func TestPlayerctlDumpCommandIntegration(t *testing.T) {
	stdout, stderr, code := runCLI(t, nil, "--all-players", "dump-json")
	if code != 0 && !strings.Contains(stderr, "failed to connect player") && !strings.Contains(stderr, "no players selected") {
		t.Logf("Warning: --all-players dump-json returned code=%d, stderr=%s", code, stderr)
	} else if code == 0 && !strings.HasPrefix(strings.TrimSpace(stdout), "[") && !strings.HasPrefix(strings.TrimSpace(stdout), "{") {
		t.Fatalf("expected JSON output (starting with [ or {), got: %s", stdout)
	}
}
