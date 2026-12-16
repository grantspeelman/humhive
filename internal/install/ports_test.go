package install

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOSFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	moved := filepath.Join(dir, "moved")
	var files OSFiles

	if err := files.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := files.CreateTemp(dir, ".file.*.tmp")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(f.Name()) != dir || !strings.HasPrefix(filepath.Base(f.Name()), ".file.") {
		t.Errorf("CreateTemp made %s, want .file.*.tmp in %s", f.Name(), dir)
	}
	if _, err := f.Write([]byte("hi")); err != nil {
		t.Fatal(err)
	}
	if err := f.Chmod(0o640); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := files.Rename(f.Name(), moved); err != nil {
		t.Fatal(err)
	}
	if data, err := files.ReadFile(moved); string(data) != "hi" || err != nil {
		t.Errorf("ReadFile = %q, %v; want hi", data, err)
	}
	if info, err := os.Stat(moved); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v (%v), want 0640", info.Mode().Perm(), err)
	}
	if err := files.SyncDir(dir); err != nil {
		t.Errorf("SyncDir(%s) = %v", dir, err)
	}
	if err := files.SyncDir(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("SyncDir of a missing directory = %v, want it not to exist", err)
	}
	if err := files.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Remove left %s (%v)", moved, err)
	}
	if f, err := files.CreateTemp(filepath.Join(dir, "missing"), "x*"); f != nil || err == nil {
		t.Errorf("CreateTemp in a missing directory = %v, %v; want an error", f, err)
	}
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
		if got := (OSFiles{}).IsExecutable(tt.path); got != tt.want {
			t.Errorf("IsExecutable(%s) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestOSFilesSameFile(t *testing.T) {
	dir := t.TempDir()
	a, b, link, missing := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "link"), filepath.Join(dir, "missing")
	os.WriteFile(a, nil, 0o600)
	os.WriteFile(b, nil, 0o600)
	if err := os.Symlink(a, link); err != nil {
		t.Fatal(err)
	}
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
		if got := (OSFiles{}).SameFile(tt.x, tt.y); got != tt.want {
			t.Errorf("SameFile(%s, %s) = %v, want %v", tt.x, tt.y, got, tt.want)
		}
	}
}

func TestExecCommands(t *testing.T) {
	var commands ExecCommands

	if path, err := commands.LookPath("sh"); err != nil || !filepath.IsAbs(path) {
		t.Errorf("LookPath(sh) = %q, %v; want its path", path, err)
	}
	if _, err := commands.LookPath("humhive-no-such-program"); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("LookPath(a missing program) error = %v, want exec.ErrNotFound", err)
	}
	if out, err := commands.Run(t.Context(), "sh", "-c", "echo out; echo err >&2"); out != "out\nerr" || err != nil {
		t.Errorf("Run = %q, %v; want both outputs, trimmed", out, err)
	}
	var exit *exec.ExitError
	if _, err := commands.Run(t.Context(), "sh", "-c", "exit 3"); !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("Run of a failing command error = %v, want exit status 3", err)
	}
}

func TestRunningBinaryIsTheTestBinary(t *testing.T) {
	got, err := RunningBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !(OSFiles{}).SameFile(got, os.Args[0]) {
		t.Errorf("RunningBinary() = %q, want the test binary %q", got, os.Args[0])
	}
	if resolvedPath, _ := filepath.EvalSymlinks(got); resolvedPath != got {
		t.Errorf("RunningBinary() = %q, want it with symlinks resolved (%q)", got, resolvedPath)
	}
}

func TestResolvedResolvesSymlinks(t *testing.T) {
	dir := t.TempDir()
	real, link := filepath.Join(dir, "real"), filepath.Join(dir, "link")
	os.WriteFile(real, nil, 0o700)
	os.Symlink(real, link)
	want, _ := filepath.EvalSymlinks(real)

	if got, err := resolved(link, nil); got != want || err != nil {
		t.Errorf("resolved(link) = %q, %v; want %q", got, err, want)
	}
	boom := errors.New("boom")
	if _, err := resolved("", boom); err != boom {
		t.Errorf("resolved after an error = %v, want that error", err)
	}
}
