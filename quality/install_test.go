package quality

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/cucumber/godog"
)

// installation is the laptop humhive install runs on in a scenario: a home
// of its own, with stand-ins for Claude Code's claude and systemd's
// systemctl on PATH, which log each call to calls.
type installation struct {
	home  string
	bin   string
	calls string
	// failing makes systemctl say the store's service isn't active.
	failing string
}

// Stand-ins for the programs humhive install drives. Each logs its
// arguments; systemctl says the service isn't active once failing exists.
const (
	fakeClaude = `#!/bin/sh
echo "claude $*" >> "%[1]s"
`
	fakeSystemctl = `#!/bin/sh
echo "systemctl $*" >> "%[1]s"
case "$*" in
*is-active*)
	if [ -e "%[2]s" ]; then echo failed; exit 3; fi
	echo active;;
esac
`
)

// nobody is the user humhive install runs as when the suite runs as root,
// as it refuses to run as root.
const nobody = 65534

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o755)
}

// newInstallation makes the scenario's laptop for humhive install.
func (w *world) newInstallation() error {
	home, err := w.temp("install")
	if err != nil {
		return err
	}
	in := &installation{
		home:    home,
		bin:     filepath.Join(home, "fakebin"),
		calls:   filepath.Join(home, "calls.log"),
		failing: filepath.Join(home, "service-fails"),
	}
	if err := writeFile(filepath.Join(in.bin, "claude"), fmt.Sprintf(fakeClaude, in.calls)); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(in.bin, "systemctl"), fmt.Sprintf(fakeSystemctl, in.calls, in.failing)); err != nil {
		return err
	}
	w.install = in
	return nil
}

// runInstall runs the release build's humhive install, as root or as an
// ordinary user, on the scenario's laptop.
func (w *world) runInstall(asRoot bool) error {
	bin, err := release.binary()
	if err != nil {
		return err
	}
	in := w.install
	cmd := exec.Command(bin, "install")
	cmd.Env = []string{"HOME=" + in.home, "PATH=" + in.bin + ":/usr/bin:/bin"}
	switch {
	case asRoot:
		// Never as the machine's real root, even when the suite is root.
		if err := asRootUser(cmd); err != nil {
			return err
		}
	case !asRoot && os.Geteuid() == 0:
		// Everything install writes or runs is in its home: hand that to
		// the user it runs as.
		if err := filepath.WalkDir(in.home, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Lchown(path, nobody, nobody)
		}); err != nil {
			return err
		}
		asUser(cmd, nobody)
	}
	out := &output{}
	cmd.Stdout, cmd.Stderr = out, out
	start := time.Now()
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting humhive install: %w", err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(60 * time.Second):
		cmd.Process.Kill()
		<-done
		return fmt.Errorf("humhive install was still running after 60s:\n%s", out)
	}
	w.run = &finished{output: out.String(), took: time.Since(start)}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		w.run.failed, w.run.code = true, exit.ExitCode()
	case err != nil:
		return err
	}
	return nil
}

func (w *world) installSteps(sc *godog.ScenarioContext) {
	sc.Given(`^Claude Code and systemd are on the laptop$`, w.newInstallation)
	sc.Given(`^the store's service stops as soon as it starts$`, func() error {
		return writeFile(w.install.failing, "")
	})
	sc.When(`^humhive install is run as root$`, func() error { return w.runInstall(true) })
	sc.When(`^humhive install is run$`, func() error { return w.runInstall(false) })
	sc.Then(`^it stops with exit code (\d+), saying "([^"]*)"$`, func(code int, says string) error {
		if !w.run.failed || w.run.code != code || !strings.Contains(w.run.output, says) {
			return fmt.Errorf("humhive install exited with code %d, want %d saying %q:\n%s", w.run.code, code, says, w.run.output)
		}
		return nil
	})
	sc.Then(`^nothing is installed or run$`, func() error {
		var errs []error
		for _, path := range []string{
			filepath.Join(w.install.home, ".local", "bin", "humhive"),
			filepath.Join(w.install.home, ".claude"),
			filepath.Join(w.install.home, ".config", "systemd"),
			w.install.calls,
		} {
			if _, err := os.Lstat(path); err == nil {
				errs = append(errs, fmt.Errorf("humhive install made %s", path))
			}
		}
		return errors.Join(errs...)
	})
}
