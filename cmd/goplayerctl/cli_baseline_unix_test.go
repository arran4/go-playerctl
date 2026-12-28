//go:build !windows && !darwin

package main

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/arran4/go-playerctl/internal/cli"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "goplayerctl")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}
	return bin
}

func TestBaselineInternalClipboardOwnerSubprocess(t *testing.T) {
	bin := buildTestBinary(t)

	payloadReader, payloadWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	statusReader, statusWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = payloadReader.Close()
		_ = payloadWriter.Close()
		_ = statusReader.Close()
		_ = statusWriter.Close()
	}()

	cmd := exec.Command(bin, cli.InternalClipboardOwnerArg)
	cmd.Stdin = payloadReader
	cmd.ExtraFiles = []*os.File{statusWriter}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start owner subprocess: %v", err)
	}
	_ = payloadReader.Close()
	_ = statusWriter.Close()

	_, _ = payloadWriter.WriteString("test-clipboard-payload")
	_ = payloadWriter.Close()

	statusLine, readErr := bufio.NewReader(statusReader).ReadString('\n')
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("expected READY or ERROR line on fd 3, got err=%v stderr=%q", readErr, stderr.String())
	}
	statusLine = strings.TrimSpace(statusLine)
	if statusLine != "READY" && !strings.HasPrefix(statusLine, "ERROR:") {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("unexpected clipboard status line: %q", statusLine)
	}
	// Terminate owner cleanly so test doesn't leak a background clipboard holder.
	_ = cmd.Process.Signal(syscall.SIGTERM)
	_ = cmd.Wait()
}

func TestBaselineMockSubprocessAndSIGTERM(t *testing.T) {
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon not found")
	}

	busCmd := exec.Command("dbus-daemon", "--session", "--print-address=1", "--nofork")
	busPipe, err := busCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := busCmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = busCmd.Process.Kill()
		_ = busCmd.Wait()
	})

	addrBytes := make([]byte, 1024)
	n, err := busPipe.Read(addrBytes)
	if err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimSpace(string(addrBytes[:n]))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)

	bin := buildTestBinary(t)
	mockCmd := exec.Command(bin, "mock")
	mockOut, err := mockCmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var mockErr bytes.Buffer
	mockCmd.Stderr = &mockErr
	if err := mockCmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if mockCmd.Process != nil {
			_ = mockCmd.Process.Kill()
		}
		_ = mockCmd.Wait()
	})

	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(mockOut).ReadString('\n')
		ready <- line
	}()
	select {
	case line := <-ready:
		if !strings.Contains(line, "org.mpris.MediaPlayer2.mock") {
			t.Fatalf("unexpected mock startup line: %q stderr=%q", line, mockErr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for mock player startup; stderr=%q", mockErr.String())
	}

	out, err := exec.Command(bin, "--player", "mock", "status").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "Playing" {
		t.Fatalf("querying mock status failed: err=%v out=%q", err, string(out))
	}

	if err := mockCmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := mockCmd.Wait(); err != nil {
		t.Fatalf("expected clean SIGTERM exit from mock, got %v (stderr=%q)", err, mockErr.String())
	}
}

func TestBaselineCompletionScripts(t *testing.T) {
	bashPath := filepath.Join("..", "..", "data", "goplayerctl.bash")
	zshPath := filepath.Join("..", "..", "data", "goplayerctl.zsh")

	bashBytes, err := os.ReadFile(bashPath)
	if err != nil {
		t.Fatal(err)
	}
	zshBytes, err := os.ReadFile(zshPath)
	if err != nil {
		t.Fatal(err)
	}

	requiredTokens := []string{
		"play", "pause", "play-pause", "stop", "next", "previous",
		"position", "volume", "rate", "status", "metadata", "format",
		"album", "artist", "title", "track", "url", "playing",
		"playlist", "tracklist", "dump", "dump-json", "tui", "daemon",
		"mock", "open", "loop", "shuffle", "version",
		"--player", "--ignore-player", "--all-players", "--list-all",
		"--format", "--follow", "--copy", "--follow-interval",
		"--indent", "--json", "--tui-scheme", "--version", "--help",
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(string(bashBytes), tok) {
			t.Errorf("bash completion missing %q", tok)
		}
		if !strings.Contains(string(zshBytes), tok) {
			t.Errorf("zsh completion missing %q", tok)
		}
	}

	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}

	if out, err := exec.Command("bash", "-n", bashPath).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v\n%s", err, out)
	}

	// Verify dynamic player and subcommand argument completions using a stub goplayerctl binary.
	stubDir := t.TempDir()
	stubBin := filepath.Join(stubDir, "goplayerctl")
	if err := os.WriteFile(stubBin, []byte("#!/usr/bin/env sh\nif [ \"$1\" = \"--list-all\" ]; then\n  printf 'vlc\\nspotify\\n'\nfi\n"), 0755); err != nil {
		t.Fatal(err)
	}

	script := `set -e
export PATH="` + stubDir + `:$PATH"
source "` + bashPath + `"
COMP_WORDS=(goplayerctl "")
COMP_CWORD=1
_goplayerctl_completions
printf 'ROOT:%s\n' "${COMPREPLY[*]}"
COMP_WORDS=(goplayerctl loop "")
COMP_CWORD=2
_goplayerctl_completions
printf 'LOOP:%s\n' "${COMPREPLY[*]}"
COMP_WORDS=(goplayerctl -p "")
COMP_CWORD=2
_goplayerctl_completions
printf 'PLAYER:%s\n' "${COMPREPLY[*]}"
COMP_WORDS=(goplayerctl --tui-scheme= v)
COMP_CWORD=2
_goplayerctl_completions
printf 'SCHEME:%s\n' "${COMPREPLY[*]}"
`
	out, err := exec.Command("bash", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("bash completion execution failed: %v\n%s", err, out)
	}
	text := string(out)
	for _, want := range []string{"ROOT:", "play-pause", "LOOP:none track playlist", "PLAYER:vlc spotify", "SCHEME:vim"} {
		if !strings.Contains(text, want) {
			t.Fatalf("completion output missing %q in:\n%s", want, text)
		}
	}
}
