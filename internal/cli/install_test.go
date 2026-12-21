package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

		assert.Equal(t, tt.code, code, "install %q exit code", tt.args)
		assert.Contains(t, stderr.String(), tt.want, "install %q", tt.args)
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
	require.Equal(t, 0, code, "install's exit code; stderr %q", &stderr)
	require.Contains(t, stdout.String(), "Humhive is installed")
	data, err := os.ReadFile(bin)
	assert.NoError(t, err)
	assert.Equal(t, "humhive", string(data), "%s should be the running binary", bin)
	assert.Contains(t, commands.Ran(), "/usr/bin/claude mcp add --scope user humhive -- "+bin+" mcp")
}

func TestInstallFailureExits1(t *testing.T) {
	commands := &fake.Commands{}
	useInstall(t, commands, "/nowhere/humhive")
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"install"}, env(nil), nil, io.Discard, &stderr)

	assert.Equal(t, 1, code, "install without HOME's exit code")
	assert.True(t, strings.HasPrefix(stderr.String(), "humhive install: can't find your home directory"),
		"install without HOME: stderr %q, want it to start with the error", &stderr)
}

func TestInstallUsesTheRealProgramsAndBinary(t *testing.T) {
	assert.IsType(t, install.ExecCommands{}, realInstallCommands)
	got, err := installExecutable()
	want, _ := install.RunningBinary()
	assert.NoError(t, err)
	assert.Equal(t, want, got, "installExecutable() should be the running binary")
	assert.Equal(t, os.Geteuid(), realInstallUID(), "installUID() should be the effective user ID")
	start := time.Now()
	realInstallSleep(10 * time.Millisecond)
	assert.GreaterOrEqual(t, time.Since(start), 10*time.Millisecond, "installSleep should pause, as time.Sleep does")
}

func TestInstallRefusesRoot(t *testing.T) {
	useInstall(t, &fake.Commands{}, "/nowhere/humhive")
	old := installUID
	t.Cleanup(func() { installUID = old })
	installUID = func() int { return 0 }
	var stderr bytes.Buffer

	code := Run(t.Context(), []string{"install"}, env(map[string]string{"HOME": t.TempDir()}), nil, io.Discard, &stderr)

	assert.Equal(t, 1, code, "install as root's exit code")
	assert.Contains(t, stderr.String(), "humhive install: run humhive install as yourself, not with sudo")
}
