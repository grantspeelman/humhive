package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/install"
)

// useInstall makes humhive install run commands through commands, as if
// running from the binary at exe, for the rest of the test.
func useInstall(t *testing.T, commands install.Commands, exe string) {
	t.Helper()
	oldCommands, oldExecutable := installCommands, installExecutable
	t.Cleanup(func() { installCommands, installExecutable = oldCommands, oldExecutable })
	installCommands = commands
	installExecutable = func() (string, error) { return exe, nil }
}

func TestInstallFlags(t *testing.T) {
	tests := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"-h"}, 0, "Usage of humhive install"},
		{[]string{"--bogus"}, 2, "flag provided but not defined"},
		{[]string{"extra"}, 2, `unexpected argument "extra"`},
	}
	for _, tt := range tests {
		var stderr bytes.Buffer

		code := Run(t.Context(), append([]string{"install"}, tt.args...), env(nil), nil, io.Discard, &stderr)

		if code != tt.code || !strings.Contains(stderr.String(), tt.want) {
			t.Errorf("install %q: exit %d, stderr %q; want exit %d and %q", tt.args, code, &stderr, tt.code, tt.want)
		}
	}
}

func TestInstallInstalls(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(t.TempDir(), "humhive")
	os.WriteFile(exe, []byte("humhive"), 0o755)
	commands := &fake.Commands{}
	useInstall(t, commands, exe)
	var stdout, stderr bytes.Buffer

	code := Run(t.Context(), []string{"install"}, env(map[string]string{"HOME": home}), nil, &stdout, &stderr)

	bin := filepath.Join(home, ".local", "bin", "humhive")
	if code != 0 || !strings.Contains(stdout.String(), "Humhive is installed") {
		t.Fatalf("install: exit %d, stdout %q, stderr %q; want 0 and the next steps", code, &stdout, &stderr)
	}
	if data, err := os.ReadFile(bin); string(data) != "humhive" {
		t.Errorf("%s = %q (%v), want the running binary", bin, data, err)
	}
	if got := commands.Ran(); !slices.Contains(got, "/usr/bin/claude mcp add --scope user humhive -- "+bin+" mcp") {
		t.Errorf("ran %q, want the MCP server added", got)
	}
}

func TestInstallFailureExits1(t *testing.T) {
	commands := &fake.Commands{}
	useInstall(t, commands, "/nowhere/humhive")
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"install"}, env(nil), nil, io.Discard, &stderr)

	if code != 1 || !strings.HasPrefix(stderr.String(), "humhive install: can't find your home directory") {
		t.Errorf("install without HOME: exit %d, stderr %q; want 1 and the error", code, &stderr)
	}
}

func TestInstallUsesTheRealProgramsAndBinary(t *testing.T) {
	if _, ok := realInstallCommands.(install.ExecCommands); !ok {
		t.Errorf("installCommands = %#v, want install.ExecCommands", realInstallCommands)
	}
	got, err := installExecutable()
	if want, _ := install.RunningBinary(); err != nil || got != want {
		t.Errorf("installExecutable() = %q, %v; want the running binary %q", got, err, want)
	}
	if got, want := realInstallUID(), os.Geteuid(); got != want {
		t.Errorf("installUID() = %d, want the effective user ID %d", got, want)
	}
	start := time.Now()
	if realInstallSleep(10 * time.Millisecond); time.Since(start) < 10*time.Millisecond {
		t.Error("installSleep didn't pause, want time.Sleep")
	}
}

func TestInstallRefusesRoot(t *testing.T) {
	useInstall(t, &fake.Commands{}, "/nowhere/humhive")
	old := installUID
	t.Cleanup(func() { installUID = old })
	installUID = func() int { return 0 }
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"install"}, env(map[string]string{"HOME": t.TempDir()}), nil, io.Discard, &stderr)

	if code != 1 || !strings.Contains(stderr.String(), "humhive install: run humhive install as yourself, not with sudo") {
		t.Errorf("install as root: exit %d, stderr %q; want 1 and the refusal", code, &stderr)
	}
}
