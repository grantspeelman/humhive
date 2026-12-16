// Package install is `humhive install`: it installs the running humhive for
// the current user, so Claude Code can deploy apps to it. It copies the
// binary to ~/.local/bin, registers the MCP server with Claude Code, writes
// the Claude Code skill and runs `humhive serve` as a systemd user service.
// Running it again (an upgrade) replaces each of them.
//
// It reaches the system only through ports: Files (the real one is OSFiles),
// Commands (ExecCommands, for claude and systemctl) and the Installer's
// Getenv and Executable functions.
package install

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Skill is the Claude Code skill, written to ~/.claude/skills/humhive/SKILL.md.
// It has the build rules; the MCP server's instructions carry the details.
//
//go:embed skill/SKILL.md
var Skill string

// StoreURL is where the installed service's store is, at `humhive serve`'s
// default address.
const StoreURL = "http://localhost:4747"

// The names install registers the server and the service under.
const (
	mcpName = "humhive"
	unit    = "humhive.service"
)

// Installer installs humhive. Every field is needed.
type Installer struct {
	Files    Files
	Commands Commands
	// Getenv reads the environment: HOME, XDG_CONFIG_HOME,
	// CLAUDE_CONFIG_DIR and PATH.
	Getenv func(string) string
	// Executable returns the running binary's path, symlinks resolved
	// (RunningBinary).
	Executable func() (string, error)
	// Out gets the progress and, at the end, the next steps.
	Out io.Writer
}

// paths are where install puts things.
type paths struct {
	bin   string // the binary
	skill string // SKILL.md
	unit  string // the systemd unit file
}

// Install installs humhive. It stops at the first step that fails, with an
// error saying which step and what to do; every step is safe to run again,
// so the fix is to run it again.
func (in Installer) Install(ctx context.Context) error {
	p, err := in.paths()
	if err != nil {
		return err
	}
	if err := in.checkPrograms(); err != nil {
		return err
	}
	if err := in.copyBinary(p.bin); err != nil {
		return err
	}
	if err := in.registerMCP(ctx, p.bin); err != nil {
		return err
	}
	if err := in.writeSkill(p.skill); err != nil {
		return err
	}
	if err := in.startService(ctx, p.bin, p.unit); err != nil {
		return err
	}
	in.nextSteps(p.bin)
	return nil
}

// paths works out where things go: the binary in ~/.local/bin, the skill in
// Claude Code's directory ($CLAUDE_CONFIG_DIR, as Claude Code itself reads
// it, else ~/.claude), and the unit in $XDG_CONFIG_HOME/systemd/user (else
// ~/.config), where systemd looks for user units.
func (in Installer) paths() (paths, error) {
	home := in.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return paths{}, errors.New("can't find your home directory: set HOME to an absolute path")
	}
	claude := in.dirFrom("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	config := in.dirFrom("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return paths{
		bin:   filepath.Join(home, ".local", "bin", "humhive"),
		skill: filepath.Join(claude, "skills", "humhive", "SKILL.md"),
		unit:  filepath.Join(config, "systemd", "user", unit),
	}, nil
}

// dirFrom is the directory in the variable, or fallback when it isn't set to
// an absolute path (the XDG spec says to ignore a relative one).
func (in Installer) dirFrom(variable, fallback string) string {
	if dir := in.Getenv(variable); filepath.IsAbs(dir) {
		return dir
	}
	return fallback
}

// checkPrograms checks claude and systemctl are there before changing
// anything, so a missing one doesn't leave a half-done install.
func (in Installer) checkPrograms() error {
	if _, err := in.Commands.LookPath("claude"); err != nil {
		return errors.New("can't find Claude Code (the claude command) on your PATH: " +
			"install Claude Code first (https://claude.com/claude-code), then run humhive install again")
	}
	if _, err := in.Commands.LookPath("systemctl"); err != nil {
		return errors.New("can't find systemctl on your PATH: humhive install runs the store as a systemd user service, " +
			"so it needs a Linux system with systemd")
	}
	return nil
}

// copyBinary copies the running binary to bin, unless it's running from
// there already.
func (in Installer) copyBinary(bin string) error {
	exe, err := in.Executable()
	if err != nil {
		return fmt.Errorf("can't find the running humhive to copy: %w", err)
	}
	if in.Files.SameFile(exe, bin) {
		fmt.Fprintf(in.Out, "humhive is already at %s\n", bin)
		return nil
	}
	data, err := in.Files.ReadFile(exe)
	if err != nil {
		return fmt.Errorf("copying humhive to %s: %w", bin, err)
	}
	if err := in.write(bin, data, 0o755); err != nil {
		return fmt.Errorf("copying humhive to %s: %w; check you can write there, then run humhive install again", bin, err)
	}
	fmt.Fprintf(in.Out, "Copied humhive to %s\n", bin)
	return nil
}

// registerMCP adds the MCP server to Claude Code, for all the user's
// projects, as the binary at bin. `claude mcp add` fails when a server of
// that name is there already, so an earlier registration (perhaps of
// another path) is removed first. That removal fails when there's none,
// which is fine, so its error is only reported if the add fails too.
func (in Installer) registerMCP(ctx context.Context, bin string) error {
	removed, removeErr := in.Commands.Run(ctx, "claude", "mcp", "remove", "--scope", "user", mcpName)
	out, err := in.Commands.Run(ctx, "claude", "mcp", "add", "--scope", "user", mcpName, "--", bin, "mcp")
	if err != nil {
		msg := fmt.Sprintf("registering the MCP server with Claude Code (claude mcp add): %v", failure(out, err))
		if removeErr != nil {
			msg += fmt.Sprintf(" (removing the old one first said: %v)", failure(removed, removeErr))
		}
		return errors.New(msg + "; check `claude mcp list` works, then run humhive install again")
	}
	fmt.Fprintln(in.Out, "Added the humhive MCP server to Claude Code, for all your projects")
	return nil
}

// writeSkill writes the Claude Code skill.
func (in Installer) writeSkill(path string) error {
	if err := in.write(path, []byte(Skill), 0o644); err != nil {
		return fmt.Errorf("writing the Claude Code skill to %s: %w; check you can write there, then run humhive install again", path, err)
	}
	fmt.Fprintf(in.Out, "Wrote the Claude Code skill to %s\n", path)
	return nil
}

// startService writes the systemd user unit and (re)starts it. It restarts
// rather than starts, so an upgrade runs the new binary; restart also
// starts a stopped unit.
func (in Installer) startService(ctx context.Context, bin, path string) error {
	if err := in.write(path, []byte(Unit(bin)), 0o644); err != nil {
		return fmt.Errorf("writing the humhive service to %s: %w; check you can write there, then run humhive install again", path, err)
	}
	for _, args := range [][]string{
		{"--user", "daemon-reload"},
		{"--user", "enable", unit},
		{"--user", "restart", unit},
	} {
		if out, err := in.Commands.Run(ctx, "systemctl", args...); err != nil {
			return fmt.Errorf("starting the humhive service (systemctl %s): %v; humhive runs as a systemd user service, "+
				"so check `systemctl --user status` works in your login session, then run humhive install again",
				strings.Join(args, " "), failure(out, err))
		}
	}
	fmt.Fprintf(in.Out, "Started the humhive service (%s), which starts when you log in\n", path)
	return nil
}

// nextSteps tells the user what's next.
func (in Installer) nextSteps(bin string) {
	fmt.Fprintf(in.Out, `
Humhive is installed. Next:
  1. The store runs at %s.
  2. The first time, log in to Tailscale, so your apps open on your phone too.
     The link is in the service log: journalctl --user -u humhive -f
  3. Start a new Claude Code session and ask it to build you an app.
`, StoreURL)
	if !in.onPath(filepath.Dir(bin)) {
		fmt.Fprintf(in.Out, `
%s isn't on your PATH. That's fine for Claude Code and the service, which
use the full path; add it to your PATH to run humhive by hand.
`, filepath.Dir(bin))
	}
}

// onPath reports whether dir is one of $PATH's directories.
func (in Installer) onPath(dir string) bool {
	for _, d := range filepath.SplitList(in.Getenv("PATH")) {
		if filepath.Clean(d) == dir {
			return true
		}
	}
	return false
}

// write writes data to path, making its directory if it's missing. It
// writes a temporary file in the same directory and renames it into place,
// so nothing ever sees half a file, and a running binary being replaced
// keeps its own copy instead of failing with "text file busy". The mode is
// set again after writing, as the umask may have narrowed it.
func (in Installer) write(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := in.Files.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%d.tmp", filepath.Base(path), os.Getpid()))
	err := in.Files.WriteFile(tmp, data, perm)
	if err == nil {
		err = in.Files.Chmod(tmp, perm)
	}
	if err == nil {
		err = in.Files.Rename(tmp, path)
	}
	if err != nil {
		in.Files.Remove(tmp)
	}
	return err
}

// failure is a command's error, with what it printed when it printed
// anything.
func failure(out string, err error) error {
	if out == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, out)
}

// Unit is the systemd user unit that runs the binary at bin as `humhive
// serve`. `humhive serve` exits when the tailnet fails (D24), so it's
// restarted, after a pause long enough that a failure that lasts doesn't
// make a fast loop. With a 10s pause, systemd's default start limit (5
// starts in 10s) is never reached, so it keeps trying.
func Unit(bin string) string {
	return `[Unit]
Description=Humhive, a private, safe home for the apps you build with AI
Documentation=https://github.com/grantspeelman/humhive

[Service]
ExecStart=` + quoteExec(bin) + ` serve
Restart=on-failure
RestartSec=10s

[Install]
WantedBy=default.target
`
}

// quoteExec quotes path for an ExecStart line: in double quotes, with
// backslashes and quotes escaped, and systemd's specifiers (%) and
// variables ($) doubled so they're taken literally.
func quoteExec(path string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`)
	return `"` + r.Replace(path) + `"`
}
