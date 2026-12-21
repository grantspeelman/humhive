package install

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOSFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	moved := filepath.Join(dir, "moved")
	var files OSFiles

	require.NoError(t, files.MkdirAll(dir, 0o755))
	f, err := files.CreateTemp(dir, ".file.*.tmp")
	require.NoError(t, err)
	assert.Equal(t, dir, filepath.Dir(f.Name()))
	assert.True(t, strings.HasPrefix(filepath.Base(f.Name()), ".file."), "CreateTemp made %q, want it to start .file.", filepath.Base(f.Name()))
	_, err = f.Write([]byte("hi"))
	require.NoError(t, err)
	require.NoError(t, f.Chmod(0o640))
	require.NoError(t, f.Sync())
	require.NoError(t, f.Close())
	require.NoError(t, files.Rename(f.Name(), moved))
	data, err := files.ReadFile(moved)
	assert.NoError(t, err)
	assert.Equal(t, "hi", string(data))
	info, err := os.Stat(moved)
	if assert.NoError(t, err) {
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	}
	assert.NoError(t, files.SyncDir(dir))
	assert.ErrorIs(t, files.SyncDir(filepath.Join(dir, "missing")), os.ErrNotExist)
	require.NoError(t, files.Remove(moved))
	_, err = os.Stat(moved)
	assert.ErrorIs(t, err, os.ErrNotExist, "Remove left %s", moved)
	missing, err := files.CreateTemp(filepath.Join(dir, "missing"), "x*")
	assert.Error(t, err)
	assert.Nil(t, missing)
}

func TestOSFilesIsExecutable(t *testing.T) {
	dir := t.TempDir()
	program, plain, link := filepath.Join(dir, "program"), filepath.Join(dir, "plain"), filepath.Join(dir, "link")
	os.WriteFile(program, nil, 0o700)
	os.WriteFile(plain, nil, 0o600)
	os.Symlink(program, link)
	tests := []struct {
		path string
		want bool
	}{
		{program, true},
		{link, true},
		{plain, false},
		{dir, false},
		{filepath.Join(dir, "missing"), false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, (OSFiles{}).IsExecutable(tt.path), "IsExecutable(%s)", tt.path)
	}
}

func TestOSFilesSameFile(t *testing.T) {
	dir := t.TempDir()
	a, b, link, missing := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "link"), filepath.Join(dir, "missing")
	os.WriteFile(a, nil, 0o600)
	os.WriteFile(b, nil, 0o600)
	require.NoError(t, os.Symlink(a, link))
	tests := []struct {
		x, y string
		want bool
	}{
		{a, a, true},
		{link, a, true},
		{a, b, false},
		{missing, a, false},
		{a, missing, false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, (OSFiles{}).SameFile(tt.x, tt.y), "SameFile(%s, %s)", tt.x, tt.y)
	}
}

func TestExecCommands(t *testing.T) {
	var commands ExecCommands

	path, err := commands.LookPath("sh")
	assert.NoError(t, err)
	assert.True(t, filepath.IsAbs(path), "LookPath(sh) = %q, want its absolute path", path)
	_, err = commands.LookPath("humhive-no-such-program")
	assert.ErrorIs(t, err, exec.ErrNotFound)
	out, err := commands.Run(t.Context(), "sh", "-c", "echo out; echo err >&2")
	assert.NoError(t, err)
	assert.Equal(t, "out\nerr", out, "want both outputs, trimmed")
	var exit *exec.ExitError
	_, err = commands.Run(t.Context(), "sh", "-c", "exit 3")
	if assert.ErrorAs(t, err, &exit) {
		assert.Equal(t, 3, exit.ExitCode())
	}
}

func TestRunningBinaryIsTheTestBinary(t *testing.T) {
	got, err := RunningBinary()
	require.NoError(t, err)
	assert.True(t, (OSFiles{}).SameFile(got, os.Args[0]), "RunningBinary() = %q, want the test binary %q", got, os.Args[0])
	resolvedPath, _ := filepath.EvalSymlinks(got)
	assert.Equal(t, resolvedPath, got, "want RunningBinary() with symlinks resolved")
}

func TestResolvedResolvesSymlinks(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real"), filepath.Join(dir, "link")
	os.WriteFile(real, nil, 0o700)
	os.Symlink(real, link)
	want, _ := filepath.EvalSymlinks(real)

	got, err := resolved(link, nil)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
	boom := errors.New("boom")
	_, err = resolved("", boom)
	assert.Same(t, boom, err, "resolved after an error should return that error")
}
