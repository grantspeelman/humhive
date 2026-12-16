package install

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Files is the filesystem, as install reads and changes it. The real one is
// OSFiles; tests wrap it to make an operation fail.
type Files interface {
	MkdirAll(dir string, perm fs.FileMode) error
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
	Chmod(name string, perm fs.FileMode) error
	Rename(from, to string) error
	Remove(name string) error
	// SameFile reports whether a and b are the same file (through symlinks
	// and hard links too). It's false if either doesn't exist.
	SameFile(a, b string) bool
}

// Commands runs the programs install drives: claude and systemctl. The
// real one is ExecCommands; fake.Commands records the calls and answers
// from a script.
type Commands interface {
	// LookPath reports whether the program name is on PATH, as exec.LookPath.
	LookPath(name string) (string, error)
	// Run runs name with args and returns what it printed (stdout and
	// stderr, trimmed), and an error if it didn't exit 0.
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// OSFiles is the real filesystem.
type OSFiles struct{}

var _ Files = OSFiles{}

// MkdirAll is os.MkdirAll.
func (OSFiles) MkdirAll(dir string, perm fs.FileMode) error { return os.MkdirAll(dir, perm) }

// ReadFile is os.ReadFile.
func (OSFiles) ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }

// WriteFile is os.WriteFile.
func (OSFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(name, data, perm)
}

// Chmod is os.Chmod.
func (OSFiles) Chmod(name string, perm fs.FileMode) error { return os.Chmod(name, perm) }

// Rename is os.Rename.
func (OSFiles) Rename(from, to string) error { return os.Rename(from, to) }

// Remove is os.Remove.
func (OSFiles) Remove(name string) error { return os.Remove(name) }

// SameFile compares the files' os.Stat results with os.SameFile.
func (OSFiles) SameFile(a, b string) bool {
	infoA, err := os.Stat(a)
	if err != nil {
		return false
	}
	infoB, err := os.Stat(b)
	if err != nil {
		return false
	}
	return os.SameFile(infoA, infoB)
}

// ExecCommands runs real programs, with os/exec.
type ExecCommands struct{}

var _ Commands = ExecCommands{}

// LookPath is exec.LookPath.
func (ExecCommands) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Run runs the program until it exits or ctx ends.
func (ExecCommands) Run(ctx context.Context, name string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// RunningBinary is the path of the running humhive, with symlinks resolved,
// so the copy is of the binary itself and not of a link to it.
func RunningBinary() (string, error) { return resolved(os.Executable()) }

// resolved resolves the symlinks in path, unless finding path failed.
func resolved(path string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
