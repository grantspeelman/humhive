package install

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

// WriteFile writes the file even when it fails, as a write that fails
// part way through leaves part of the file behind.
func (f *failingFiles) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if err := f.OSFiles.WriteFile(name, data, perm); err != nil {
		return err
	}
	return f.fails("write", name)
}

func (f *failingFiles) Chmod(name string, perm fs.FileMode) error {
	if err := f.fails("chmod", name); err != nil {
		return err
	}
	return f.OSFiles.Chmod(name, perm)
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
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	s := &setup{
		home:     t.TempDir(),
		running:  filepath.Join(t.TempDir(), "humhive"),
		files:    &failingFiles{},
		commands: &fake.Commands{},
		out:      &bytes.Buffer{},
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

// commandsFor are the commands an install of the binary at bin runs.
func commandsFor(bin string) []string {
	return []string{
		"claude mcp remove --scope user humhive",
		"claude mcp add --scope user humhive -- " + bin + " mcp",
		"systemctl --user daemon-reload",
		"systemctl --user enable humhive.service",
		"systemctl --user restart humhive.service",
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
	wantFile(t, s.unit(), Unit(s.bin()), 0o644)
	for _, dir := range []string{s.bin(), s.skill(), s.unit()} {
		noTempFiles(t, filepath.Dir(dir))
	}
	if got, want := s.commands.Ran(), commandsFor(s.bin()); !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
	out := s.out.String()
	for _, want := range []string{
		"Copied humhive to " + s.bin(),
		"Added the humhive MCP server to Claude Code",
		"Wrote the Claude Code skill to " + s.skill(),
		"Started the humhive service (" + s.unit() + ")",
		"The store runs at http://localhost:4747",
		"journalctl --user -u humhive -f",
		"Start a new Claude Code session",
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
	// The old binary is still running, as the service.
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
	wantFile(t, s.unit(), Unit(s.bin()), 0o644)
	// The service is restarted, so it runs the new binary.
	if got := s.commands.Ran(); got[len(got)-1] != "systemctl --user restart humhive.service" {
		t.Errorf("ran %q, want the service restarted last", got)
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
	if got, want := s.commands.Ran(), commandsFor(s.bin()); !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
}

func TestInstallFollowsTheConfigDirectories(t *testing.T) {
	s := newSetup(t)
	claude, config := t.TempDir(), t.TempDir()
	s.vars["CLAUDE_CONFIG_DIR"] = claude
	s.vars["XDG_CONFIG_HOME"] = config
	// ~/.local/bin is on PATH, as an unclean path.
	s.vars["PATH"] = "/usr/bin:" + s.home + "/.local/bin/"

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, filepath.Join(claude, "skills", "humhive", "SKILL.md"), Skill, 0o644)
	wantFile(t, filepath.Join(config, "systemd", "user", "humhive.service"), Unit(s.bin()), 0o644)
	if strings.Contains(s.out.String(), "isn't on your PATH") {
		t.Errorf("install said %q, want no PATH note when ~/.local/bin is on PATH", s.out)
	}
}

func TestInstallIgnoresRelativeConfigDirectories(t *testing.T) {
	s := newSetup(t)
	s.vars["CLAUDE_CONFIG_DIR"] = "claude"
	s.vars["XDG_CONFIG_HOME"] = "config"

	if err := s.in.Install(t.Context()); err != nil {
		t.Fatal(err)
	}

	wantFile(t, s.skill(), Skill, 0o644)
	wantFile(t, s.unit(), Unit(s.bin()), 0o644)
}

func TestInstallFailures(t *testing.T) {
	boom := errors.New("boom")
	failed := fake.Result{Output: "it went wrong", Err: boom}
	tests := []struct {
		name  string
		setup func(s *setup)
		want  string
		// ran is how many of the install's commands ran.
		ran int
	}{
		{"no home", func(s *setup) { s.vars["HOME"] = "home" }, "can't find your home directory: set HOME", 0},
		{"no claude", func(s *setup) { s.commands.Missing = []string{"claude"} }, "install Claude Code first", 0},
		{"no systemctl", func(s *setup) { s.commands.Missing = []string{"systemctl"} }, "needs a Linux system with systemd", 0},
		{"no running binary", func(s *setup) { s.in.Executable = func() (string, error) { return "", boom } },
			"can't find the running humhive to copy: boom", 0},
		{"can't read the binary", func(s *setup) { s.files.op, s.files.part, s.files.err = "read", "", boom },
			"copying humhive to ", 0},
		{"can't make ~/.local/bin", func(s *setup) { s.files.op, s.files.part, s.files.err = "mkdir", "bin", boom },
			"copying humhive to ", 0},
		{"can't write the binary", func(s *setup) { s.files.op, s.files.part, s.files.err = "write", "humhive.", boom },
			"copying humhive to ", 0},
		{"can't chmod the binary", func(s *setup) { s.files.op, s.files.part, s.files.err = "chmod", "humhive.", boom },
			"copying humhive to ", 0},
		{"can't rename the binary", func(s *setup) { s.files.op, s.files.part, s.files.err = "rename", "/bin/humhive", boom },
			"copying humhive to ", 0},
		{"claude mcp add fails", func(s *setup) {
			s.commands.Results = map[string]fake.Result{commandsFor(s.bin())[1]: failed}
		}, "registering the MCP server with Claude Code (claude mcp add): boom: it went wrong; check `claude mcp list` works", 2},
		{"claude mcp remove and add fail", func(s *setup) {
			s.commands.Results = map[string]fake.Result{
				commandsFor(s.bin())[0]: {Output: `No MCP server named "humhive" in user scope`, Err: boom},
				commandsFor(s.bin())[1]: {Err: boom},
			}
		}, `(claude mcp add): boom (removing the old one first said: boom: No MCP server named "humhive" in user scope)`, 2},
		{"can't write the skill", func(s *setup) { s.files.op, s.files.part, s.files.err = "rename", "SKILL.md", boom },
			"writing the Claude Code skill to ", 2},
		{"can't write the unit", func(s *setup) { s.files.op, s.files.part, s.files.err = "write", "humhive.service.", boom },
			"writing the humhive service to ", 2},
		{"daemon-reload fails", func(s *setup) {
			s.commands.Results = map[string]fake.Result{commandsFor(s.bin())[2]: {Output: "Failed to connect to bus", Err: boom}}
		}, "starting the humhive service (systemctl --user daemon-reload): boom: Failed to connect to bus; " +
			"humhive runs as a systemd user service, so check `systemctl --user status` works", 3},
		{"enable fails", func(s *setup) { s.commands.Results = map[string]fake.Result{commandsFor(s.bin())[3]: failed} },
			"(systemctl --user enable humhive.service): boom", 4},
		{"restart fails", func(s *setup) { s.commands.Results = map[string]fake.Result{commandsFor(s.bin())[4]: failed} },
			"(systemctl --user restart humhive.service): boom", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSetup(t)
			tt.setup(s)

			err := s.in.Install(t.Context())

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Install() = %v, want an error with %q", err, tt.want)
			}
			if got, want := s.commands.Ran(), commandsFor(s.bin())[:tt.ran]; !slices.Equal(got, want) {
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
	for _, want := range []string{"build", "app", "phone", "change", "remove"} {
		if !strings.Contains(front, want) {
			t.Errorf("SKILL.md's description doesn't mention %q, so Claude Code may not load it for that", want)
		}
	}
	for _, want := range []string{
		"self-contained HTML file", "no requests to other sites", "localStorage", "<title>",
		"absolute path", "deploy_app", "slug", "list_apps", "remove_app", "only when the user asks",
		"message for the user", "QR code", "code block", "never draw one yourself",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SKILL.md doesn't mention %q", want)
		}
	}
}

func TestTheUnitRunsServeAndRestartsSlowly(t *testing.T) {
	got := Unit("/home/me/.local/bin/humhive")

	for _, want := range []string{
		"\nExecStart=\"/home/me/.local/bin/humhive\" serve\n",
		"\nRestart=on-failure\n",
		"\nRestartSec=10s\n",
		"\n[Install]\nWantedBy=default.target\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Unit() = %q, want it to have %q", got, want)
		}
	}
}

func TestTheUnitQuotesThePath(t *testing.T) {
	got := Unit(`/home/me "100%" $HOME\bin/humhive`)

	if want := `ExecStart="/home/me \"100%%\" $$HOME\\bin/humhive" serve`; !strings.Contains(got, want) {
		t.Errorf("Unit() = %q, want it to have %q", got, want)
	}
}
