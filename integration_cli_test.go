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
	noBusEnv := []string{"DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent/dbus"}
	for _, args := range [][]string{
		{"version"},
		{"--version"},
		{"-v"},
		{"status", "--version"},
		{"status", "-v"},
		{"--version", "status"},
		{"-v", "status"},
		{"daemon", "--version"},
		{"daemon", "-v"},
		{"daemon", "--", "--version"},
	} {
		stdout, stderr, code := runCLI(t, noBusEnv, args...)
		if code != 0 || !strings.Contains(stdout, "Version:") || !strings.Contains(stdout, "Commit:") || !strings.Contains(stdout, "Date:") || stderr != "" {
			t.Fatalf("%v failed: code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestPlayerctlReleaseVersionMetadataIntegration(t *testing.T) {
	binName := "goplayerctl-release"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	releaseBin := filepath.Join(t.TempDir(), binName)
	ldflags := "-X main.version=1.2.3-rc1 -X main.commit=abc1234 -X main.date=2026-12-08"
	buildCmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", releaseBin, "./cmd/goplayerctl")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build release binary: %v\n%s", err, out)
	}

	want := "Version: 1.2.3-rc1\nCommit: abc1234\nDate: 2026-12-08\n"
	noBusEnv := append(os.Environ(), "DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent/dbus")
	for _, args := range [][]string{
		{"version"},
		{"--version"},
		{"-v"},
		{"status", "--version"},
		{"status", "-v"},
		{"daemon", "--version"},
		{"daemon", "-v"},
		{"daemon", "--", "--version"},
	} {
		cmd := exec.Command(releaseBin, args...)
		cmd.Env = noBusEnv
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("%v failed: err=%v stdout=%q stderr=%q", args, err, stdout.String(), stderr.String())
		}
		if stdout.String() != want || stderr.Len() != 0 {
			t.Fatalf("%v output mismatch: got stdout=%q want=%q stderr=%q", args, stdout.String(), want, stderr.String())
		}
	}
}

func TestCLIHelp(t *testing.T) {
	// Generated help/usage defaults (#479): -h/--help, help, and bare invocation exit 0 and write usage to stderr.
	for _, args := range [][]string{nil, {"-h"}, {"--help"}, {"help"}} {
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
	if code != 0 || stdout != "" || !strings.Contains(stderr, "Usage: goplayerctl") || !strings.Contains(stderr, "--tui-scheme") {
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
		{"template-help-before-status", noBusEnv, []string{"--template-help", "status"}, 0, "Available Variables:", ""},
		{"template-help-after-status", noBusEnv, []string{"status", "--template-help"}, 0, "Available Variables:", ""},
		{"list-all-before-status-no-bus", noBusEnv, []string{"--list-all", "status"}, 1, "", "failed to list players"},
		{"list-all-after-status-no-bus", noBusEnv, []string{"status", "--list-all"}, 1, "", "failed to list players"},
		{"status-extra-positional", noBusEnv, []string{"status", "extra"}, 1, "", "expected at most 0 positional arguments"},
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

func TestPlayerctlEarlyRootFlagsMockDBusIntegration(t *testing.T) {
	if _, err := exec.LookPath("dbus-run-session"); err != nil {
		t.Skip("dbus-run-session not available")
	}
	script := `set -e
bin="$1"
# Point system bus at the isolated session bus so --list-all works without /var/run/dbus/system_bus_socket.
export DBUS_SYSTEM_BUS_ADDRESS="$DBUS_SESSION_BUS_ADDRESS"
"$bin" mock >/dev/null 2>&1 &
mock_pid=$!
trap 'kill "$mock_pid" 2>/dev/null || true; wait "$mock_pid" 2>/dev/null || true' EXIT
ready=0
for i in $(seq 1 50); do
  if "$bin" --player mock status >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.1
done
test "$ready" -eq 1
"$bin" --player mock play >/dev/null
check_case() {
  want="$1"
  shift
  out="$("$bin" "$@")"
  case "$out" in
    *"$want"*) ;;
    *) echo "FAIL $* => $out (want $want)" >&2; exit 1 ;;
  esac
  st="$("$bin" --player mock status)"
  if [ "$st" != "Playing" ]; then
    echo "FAIL $* mutated status to $st" >&2
    exit 1
  fi
}
check_case "mock" --list-all status
check_case "mock" status --list-all
check_case "Available Variables:" --template-help status
check_case "Available Variables:" status --template-help
check_case "mock" --player mock --list-all pause
check_case "mock" --player mock pause --list-all
check_case "Available Variables:" --player mock --template-help pause
check_case "Available Variables:" --player mock pause --template-help
`
	cmd := exec.Command("dbus-run-session", "--", "sh", "-c", script, "sh", builtBinary)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated D-Bus early-flag integration failed: %v\n%s", err, out)
	}
}
