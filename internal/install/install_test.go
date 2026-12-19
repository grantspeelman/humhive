package install

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/fake"
)

var _ Commands = (*fake.Commands)(nil)

// failingFiles is the real filesystem, except that the operation op fails
// with err on a path that has part in it. It records the paths ReadFile reads.
type failingFiles struct {
	OSFiles
	op, part string
	err      error
	read     []string
}

func (f *failingFiles) fails(op, name string) error {
	if op == f.op && strings.Contains(name, f.part) {
		return f.err
	}
	return nil
}

func (f *failingFiles) MkdirAll(dir string, perm fs.FileMode) error {
	if err := f.fails("mkdir", dir); err != nil {
		return err
	}
	return f.OSFiles.MkdirAll(dir, perm)
}

func (f *failingFiles) ReadFile(name string) ([]byte, error) {
	f.read = append(f.read, name)
	if err := f.fails("read", name); err != nil {
		return nil, err
	}
	return f.OSFiles.ReadFile(name)
}

// CreateTemp creates the real file, in a wrapper that can fail too.
func (f *failingFiles) CreateTemp(dir, pattern string) (TempFile, error) {
	if err := f.fails("create", dir); err != nil {
		return nil, err
	}
	file, err := f.OSFiles.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	return &failingTemp{TempFile: file, files: f}, nil
}

// failingTemp is a real temporary file, except that the operation its
// failingFiles names fails on it.
type failingTemp struct {
	TempFile
	files *failingFiles
}

// Write writes the data even when it fails, as a write that fails part way
// through leaves part of the file behind.
func (t *failingTemp) Write(data []byte) (int, error) {
	n, err := t.TempFile.Write(data)
	if err != nil {
		return n, err
	}
	return n, t.files.fails("write", t.Name())
}

func (t *failingTemp) Chmod(perm fs.FileMode) error {
	if err := t.files.fails("chmod", t.Name()); err != nil {
		return err
	}
	return t.TempFile.Chmod(perm)
}

func (t *failingTemp) Sync() error {
	if err := t.files.fails("sync", t.Name()); err != nil {
		return err
	}
	return t.TempFile.Sync()
}

// Close closes the file even when it fails.
func (t *failingTemp) Close() error {
	if err := t.TempFile.Close(); err != nil {
		return err
	}
	return t.files.fails("close", t.Name())
}

func (f *failingFiles) SyncDir(dir string) error {
	if err := f.fails("syncdir", dir); err != nil {
		return err
	}
	return f.OSFiles.SyncDir(dir)
}

func (f *failingFiles) Rename(from, to string) error {
	if err := f.fails("rename", to); err != nil {
		return err
	}
	return f.OSFiles.Rename(from, to)
}

// setup is an installer for a user whose home is a temporary directory,
// running a humhive binary from another, with the filesystem and the
// commands faked.
type setup struct {
	in       Installer
	home     string
	running  string
	files    *failingFiles
	commands *fake.Commands
	vars     map[string]string
	out      *bytes.Buffer
	uid      int
	slept    []time.Duration
	// claude is where the claude command is found.
	claude string
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	s := &setup{
		home:     t.TempDir(),
		running:  filepath.Join(t.TempDir(), "humhive"),
		files:    &failingFiles{},
		commands: &fake.Commands{},
		out:      &bytes.Buffer{},
		uid:      1000,
		claude:   "/usr/bin/claude",
	}
	if err := os.WriteFile(s.running, []byte("the new humhive"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.vars = map[string]string{"HOME": s.home, "PATH": "/usr/bin:/bin"}
	s.in = Installer{
		Files:      s.files,
		Commands:   s.commands,
		Getenv:     func(k string) string { return s.vars[k] },
		Executable: func() (string, error) { return s.running, nil },
		UID:        func() int { return s.uid },
		Sleep:      func(d time.Duration) { s.slept = append(s.slept, d) },
		Out:        s.out,
	}
	return s
}

func (s *setup) bin() string { return filepath.Join(s.home, ".local", "bin", "humhive") }
func (s *setup) skill() string {
	return filepath.Join(s.home, ".claude", "skills", "humhive", "SKILL.md")
}
func (s *setup) unit() string {
	return filepath.Join(s.home, ".config", "systemd", "user", "humhive.service")
}

// commands are the commands an install runs.
func (s *setup) wantRan() []string {
	return []string{
		s.claude + " mcp remove --scope user humhive",
		s.claude + " mcp add --scope user humhive -- " + s.bin() + " mcp",
		"systemctl --user daemon-reload",
		"systemctl --user enable humhive.service",
		"systemctl --user restart humhive.service",
		"systemctl --user is-active humhive.service",
	}
}

// wantFile fails the test unless the file at path has the content and mode.
func wantFile(t *testing.T, path, content string, mode fs.FileMode) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("%s = %q, want %q", path, got, content)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
		t.Errorf("%s has mode %v (%v), want %v", path, info.Mode().Perm(), err, mode)
	}
}

// noTempFiles fails the test if a temporary file is left in dir.
func noTempFiles(t *testing.T, dir string) {
	t.Helper()
	tmps, _ := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if len(tmps) > 0 {
		t.Errorf("temporary files left behind: %q", tmps)
	}
}

func TestInstallInstallsEverything(t *testing.T) {
	s := newSetup(t)

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, s.bin(), "the new humhive", 0o755)
	wantFile(t, s.skill(), Skill, 0o644)
	wantFile(t, s.unit(), Unit(s.bin(), nil), 0o644)
	for _, dir := range []string{s.bin(), s.skill(), s.unit()} {
		noTempFiles(t, filepath.Dir(dir))
	}
	if got, want := s.commands.Ran(), s.wantRan(); !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
	// It waits after the restart, then checks the service is still running.
	if want := []time.Duration{settle}; !slices.Equal(s.slept, want) {
		t.Errorf("slept %v, want %v", s.slept, want)
	}
	out := s.out.String()
	for _, want := range []string{
		"Copied humhive to " + s.bin(),
		"Added the humhive MCP server to Claude Code",
		"Wrote the Claude Code skill to " + s.skill(),
		"Started the humhive service (" + s.unit() + ")",
		"The store runs at http://localhost:4747",
		"The store page shows a \"Log in to Tailscale\" link at the top until you do.",
		"The link is also in the service log: journalctl --user -u humhive -f",
		"Start a new Claude Code session",
		"If you added humhive to Claude Code by hand before, remove that with\nclaude mcp remove humhive in that project.",
		filepath.Dir(s.bin()) + " isn't on your PATH",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("install said %q, want it to say %q", out, want)
		}
	}
}

func TestInstallAgainReplacesEverything(t *testing.T) {
	s := newSetup(t)
	for _, path := range []string{s.bin(), s.skill(), s.unit()} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte("the old one"), 0o600)
	}
	// An open handle on the old binary keeps reading the old one: the new
	// binary is a new file renamed into place, not the old file rewritten.
	old, err := os.Open(s.bin())
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, s.bin(), "the new humhive", 0o755)
	wantFile(t, s.skill(), Skill, 0o644)
	wantFile(t, s.unit(), Unit(s.bin(), nil), 0o644)
	if data, _ := io.ReadAll(old); string(data) != "the old one" {
		t.Errorf("the old binary's open handle reads %q, want the old binary", data)
	}
	// The service is restarted, so it runs the new binary.
	if got := s.commands.Ran(); !slices.Contains(got, "systemctl --user restart humhive.service") {
		t.Errorf("ran %q, want the service restarted", got)
	}
}

func TestInstallFromTheInstalledBinaryDoesntCopyIt(t *testing.T) {
	s := newSetup(t)
	os.MkdirAll(filepath.Dir(s.bin()), 0o755)
	os.WriteFile(s.bin(), []byte("the installed humhive"), 0o755)
	s.running = s.bin()

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, s.bin(), "the installed humhive", 0o755)
	if len(s.files.read) > 0 {
		t.Errorf("read %q, want the binary left as it is", s.files.read)
	}
	if !strings.Contains(s.out.String(), "humhive is already at "+s.bin()) {
		t.Errorf("install said %q, want it to say the binary is in place", s.out)
	}
	if got, want := s.commands.Ran(), s.wantRan(); !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
}

func TestInstallFollowsTheConfigDirectories(t *testing.T) {
	s := newSetup(t)
	claude, config, data, state := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	s.vars["CLAUDE_CONFIG_DIR"] = claude
	s.vars["XDG_CONFIG_HOME"] = config
	s.vars["XDG_DATA_HOME"] = data
	s.vars["XDG_STATE_HOME"] = state
	// ~/.local/bin is on PATH, as an unclean path.
	s.vars["PATH"] = "/usr/bin:" + s.home + "/.local/bin/"

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, filepath.Join(claude, "skills", "humhive", "SKILL.md"), Skill, 0o644)
	// The service keeps its apps and tailnet state where humhive serve run
	// by hand would.
	wantFile(t, filepath.Join(config, "systemd", "user", "humhive.service"),
		Unit(s.bin(), []string{"XDG_DATA_HOME=" + data, "XDG_STATE_HOME=" + state}), 0o644)
	if strings.Contains(s.out.String(), "isn't on your PATH") {
		t.Errorf("install said %q, want no PATH note when ~/.local/bin is on PATH", s.out)
	}
}

func TestInstallIgnoresRelativeDirectories(t *testing.T) {
	s := newSetup(t)
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		s.vars[name] = "relative"
	}

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, s.skill(), Skill, 0o644)
	wantFile(t, s.unit(), Unit(s.bin(), nil), 0o644)
}

// writeProgram writes an executable file at path.
func writeProgram(t *testing.T, path string, mode fs.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
		t.Fatal(err)
	}
}

func TestInstallFindsClaudeOffPath(t *testing.T) {
	tests := []struct {
		name string
		// place puts claude (or something that isn't it) where it's found,
		// and returns where install should find it.
		place func(t *testing.T, s *setup) string
	}{
		{"in ~/.local/bin", func(t *testing.T, s *setup) string {
			path := filepath.Join(s.home, ".local", "bin", "claude")
			writeProgram(t, path, 0o755)
			return path
		}},
		{"in ~/.claude/local", func(t *testing.T, s *setup) string {
			path := filepath.Join(s.home, ".claude", "local", "claude")
			writeProgram(t, path, 0o755)
			return path
		}},
		{"in $CLAUDE_CONFIG_DIR/local", func(t *testing.T, s *setup) string {
			s.vars["CLAUDE_CONFIG_DIR"] = t.TempDir()
			path := filepath.Join(s.vars["CLAUDE_CONFIG_DIR"], "local", "claude")
			writeProgram(t, path, 0o755)
			return path
		}},
		{"in ~/.claude/local with $CLAUDE_CONFIG_DIR set", func(t *testing.T, s *setup) string {
			s.vars["CLAUDE_CONFIG_DIR"] = t.TempDir()
			path := filepath.Join(s.home, ".claude", "local", "claude")
			writeProgram(t, path, 0o755)
			return path
		}},
		{"past a ~/.local/bin/claude that can't run", func(t *testing.T, s *setup) string {
			writeProgram(t, filepath.Join(s.home, ".local", "bin", "claude"), 0o644)
			path := filepath.Join(s.home, ".claude", "local", "claude")
			writeProgram(t, path, 0o755)
			return path
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSetup(t)
			s.commands.Missing = []string{"claude"}
			s.claude = tt.place(t, s)

			if err := s.in.Install(t.Context()); err != nil {
				t.Fatal(err)
			}

			if got, want := s.commands.Ran(), s.wantRan(); !slices.Equal(got, want) {
				t.Errorf("ran %q, want %q", got, want)
			}
		})
	}
}

func TestInstallFailures(t *testing.T) {
	boom := errors.New("boom")
	failed := fake.Result{Output: "it went wrong", Err: boom}
	failFiles := func(op, part string) func(s *setup) {
		return func(s *setup) { s.files.op, s.files.part, s.files.err = op, part, boom }
	}
	tests := []struct {
		name  string
		setup func(s *setup)
		want  string
		// ran is how many of the install's commands ran.
		ran int
	}{
		{"as root", func(s *setup) { s.uid = 0 }, "run humhive install as yourself, not with sudo", 0},
		{"no home", func(s *setup) { s.vars["HOME"] = "home" }, "can't find your home directory: set HOME", 0},
		{"no claude", func(s *setup) { s.commands.Missing = []string{"claude"} },
			"can't find Claude Code (the claude command) on your PATH, in ~/.local/bin or in ", 0},
		{"no claude with $CLAUDE_CONFIG_DIR set", func(s *setup) {
			s.commands.Missing = []string{"claude"}
			s.vars["CLAUDE_CONFIG_DIR"] = "/claude"
		}, "in ~/.local/bin or in /claude/local/claude or in /", 0},
		{"only a claude directory", func(s *setup) {
			s.commands.Missing = []string{"claude"}
			os.MkdirAll(filepath.Join(s.home, ".local", "bin", "claude"), 0o755)
		}, "install Claude Code first", 0},
		{"no systemctl", func(s *setup) { s.commands.Missing = []string{"systemctl"} }, "needs a Linux system with systemd", 0},
		{"no running binary", func(s *setup) { s.in.Executable = func() (string, error) { return "", boom } },
			"can't find the running humhive to copy: boom", 0},
		{"can't read the binary", failFiles("read", ""), "copying humhive to ", 0},
		{"can't make ~/.local/bin", failFiles("mkdir", "bin"), "copying humhive to ", 0},
		{"can't create the binary", failFiles("create", "bin"), "copying humhive to ", 0},
		{"can't write the binary", failFiles("write", ".humhive."), "copying humhive to ", 0},
		{"can't chmod the binary", failFiles("chmod", ".humhive."), "copying humhive to ", 0},
		{"can't sync the binary", failFiles("sync", ".humhive."), "copying humhive to ", 0},
		{"can't close the binary", failFiles("close", ".humhive."), "copying humhive to ", 0},
		{"can't rename the binary", failFiles("rename", "/bin/humhive"), "copying humhive to ", 0},
		{"can't sync ~/.local/bin", failFiles("syncdir", "/bin"), "copying humhive to ", 0},
		{"claude mcp add fails", func(s *setup) {
			s.commands.Results = map[string]fake.Result{s.wantRan()[1]: failed}
		}, "registering the MCP server with Claude Code (claude mcp add): boom: it went wrong; check `/usr/bin/claude mcp list` works", 2},
		{"claude mcp remove and add fail", func(s *setup) {
			s.commands.Results = map[string]fake.Result{
				s.wantRan()[0]: {Output: `No MCP server named "humhive" in user scope`, Err: boom},
				s.wantRan()[1]: {Err: boom},
			}
		}, `(claude mcp add): boom (removing the old one first said: boom: No MCP server named "humhive" in user scope)`, 2},
		{"can't write the skill", failFiles("rename", "SKILL.md"), "writing the Claude Code skill to ", 2},
		{"can't write the unit", failFiles("write", ".humhive.service."), "writing the humhive service to ", 2},
		{"daemon-reload fails", func(s *setup) {
			s.commands.Results = map[string]fake.Result{s.wantRan()[2]: {Output: "Failed to connect to bus", Err: boom}}
		}, "starting the humhive service (systemctl --user daemon-reload): boom: Failed to connect to bus; " +
			"humhive runs as a systemd user service, so check `systemctl --user status` works", 3},
		{"enable fails", func(s *setup) { s.commands.Results = map[string]fake.Result{s.wantRan()[3]: failed} },
			"(systemctl --user enable humhive.service): boom", 4},
		{"restart fails", func(s *setup) { s.commands.Results = map[string]fake.Result{s.wantRan()[4]: failed} },
			"(systemctl --user restart humhive.service): boom", 5},
		// humhive serve started, then failed (the port is taken, say), and
		// the unit is waiting to restart it.
		{"the service doesn't stay up", func(s *setup) {
			s.commands.Results = map[string]fake.Result{s.wantRan()[5]: {Output: "activating", Err: boom}}
		}, "the humhive service didn't start (systemctl --user is-active humhive.service: boom: activating): " +
			"see why in its log, journalctl --user -u humhive; is another humhive serve already using port 4747?", 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSetup(t)
			tt.setup(s)

			err := s.in.Install(t.Context())

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Install() = %v, want an error with %q", err, tt.want)
			}
			if got, want := s.commands.Ran(), s.wantRan()[:tt.ran]; !slices.Equal(got, want) {
				t.Errorf("ran %q, want %q", got, want)
			}
			for _, dir := range []string{s.bin(), s.skill(), s.unit()} {
				noTempFiles(t, filepath.Dir(dir))
			}
			if strings.Contains(s.out.String(), "Humhive is installed") {
				t.Errorf("install said %q after failing, want no next steps", s.out)
			}
		})
	}
}

func TestTheSkillHasTheBuildRules(t *testing.T) {
	if !strings.HasPrefix(Skill, "---\nname: humhive\ndescription: ") {
		t.Errorf("SKILL.md starts %q, want frontmatter with the name and a description", Skill[:40])
	}
	front, body, ok := strings.Cut(strings.TrimPrefix(Skill, "---\n"), "\n---\n")
	if !ok {
		t.Fatal("SKILL.md's frontmatter doesn't end")
	}
	for _, want := range []string{
		"Builds small single-page web apps", "hosts them privately with Humhive", "put an app on their phone",
		"change, fix or remove", "Not for work on an existing codebase or project.",
	} {
		if !strings.Contains(front, want) {
			t.Errorf("SKILL.md's description doesn't mention %q, so Claude Code may not load it for that", want)
		}
	}
	for _, want := range []string{
		"self-contained HTML file", "no requests to other sites", "localStorage", "<title>",
		"mcp__humhive__deploy_app", "mcp__humhive__list_apps", "mcp__humhive__remove_app",
		"absolute path", "deploy_app", "slug", "list_apps", "remove_app", "only when the user asks",
		"message for the user", "QR code", "code block", "never draw one yourself",
		"The user doesn't see tool output in Claude Code, only your answer",
		"Paste it as Markdown, not inside a code block of its own, and leave out the note to you that comes before it",
		"one short line of your own, such as `Here's your tracker:`, then the message pasted whole, line for line",
		"If the deploy's reply says the app has no link yet", "the store page has the QR code to scan",
		"every deploy that gives a link, updates included", "no link yet", "log in to Tailscale",
		"the store page shows the login link; the reply gives its address",
		"Once the user has logged in, call `list_apps`", "To change or fix an app, update it",
		"run `humhive install` and then start a new Claude Code session",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SKILL.md doesn't mention %q", want)
		}
	}
}

func TestTheUnitRunsServeAndRestartsSlowly(t *testing.T) {
	got := Unit("/home/me/.local/bin/humhive", nil)

	for _, want := range []string{
		"\nType=exec\n",
		"\nExecStart=\"/home/me/.local/bin/humhive\" serve\n",
		"\nRestart=on-failure\n",
		"\nRestartSec=10s\n",
		"\n[Install]\nWantedBy=default.target\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Unit() = %q, want it to have %q", got, want)
		}
	}
	if strings.Contains(got, "Environment=") {
		t.Errorf("Unit() = %q, want no environment", got)
	}
}

func TestTheUnitQuotesThePathAndEnvironment(t *testing.T) {
	got := Unit(`/home/me "100%" $HOME\bin/humhive`, []string{`XDG_DATA_HOME=/d "50%" $x\y`, "XDG_STATE_HOME=/s"})

	for _, want := range []string{
		`ExecStart="/home/me \"100%%\" $$HOME\\bin/humhive" serve`,
		// Environment lines don't expand variables, so $ stays as it is.
		"\n" + `Environment="XDG_DATA_HOME=/d \"50%%\" $x\\y"` + "\n" + `Environment="XDG_STATE_HOME=/s"` + "\nExecStart=",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Unit() = %q, want it to have %q", got, want)
		}
	}
}
