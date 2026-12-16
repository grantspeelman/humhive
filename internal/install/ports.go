package install

import (
	"context"
	"errors"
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
	// CreateTemp creates a new file in dir, with a random name made from
	// pattern, as os.CreateTemp.
	CreateTemp(dir, pattern string) (TempFile, error)
	Rename(from, to string) error
	// SyncDir flushes the directory dir to disk, so a rename in it
	// survives a crash.
	SyncDir(dir string) error
	Remove(name string) error
	// SameFile reports whether a and b are the same file (through symlinks
	// and hard links too). It's false if either doesn't exist.
	SameFile(a, b string) bool
	// IsExecutable reports whether name is a regular file (through
	// symlinks) that someone may run.
	IsExecutable(name string) bool
}

// TempFile is a new file being written, as *os.File.
type TempFile interface {
	Name() string
	Write(data []byte) (int, error)
	Chmod(perm fs.FileMode) error
	// Sync flushes the file to disk.
	Sync() error
	Close() error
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

// CreateTemp is os.CreateTemp.
func (OSFiles) CreateTemp(dir, pattern string) (TempFile, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Rename is os.Rename.
func (OSFiles) Rename(from, to string) error { return os.Rename(from, to) }

// SyncDir opens dir and syncs it.
func (OSFiles) SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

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

// IsExecutable stats name and checks it's a regular file with an execute
// bit set.
func (OSFiles) IsExecutable(name string) bool {
	info, err := os.Stat(name)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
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
