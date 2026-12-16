package install

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOSFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	file, moved := filepath.Join(dir, "file"), filepath.Join(dir, "moved")
	var files OSFiles

	if err := files.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := files.Chmod(file, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := files.Rename(file, moved); err != nil {
		t.Fatal(err)
	}
	if data, err := files.ReadFile(moved); string(data) != "hi" || err != nil {
		t.Errorf("ReadFile = %q, %v; want hi", data, err)
	}
	if info, err := os.Stat(moved); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v (%v), want 0640", info.Mode().Perm(), err)
	}
	if err := files.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Remove left %s (%v)", moved, err)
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
