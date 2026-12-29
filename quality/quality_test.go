// Package quality runs Humhive's quality requirements (security, privacy,
// reliability and the rest) in *.feature with godog, under go test (ADR
// 0030). Each scenario is a quality attribute scenario: Given is the
// environment, When the stimulus, Then the response with its measure, and it
// carries its ISO 25010 tag (@security, @privacy, @reliability, ...).
// Scenarios tagged @pending are skipped. `rake quality` runs them.
//
// Unlike features/, which calls the store's handler in-process, the steps
// here drive the built humhive end to end: they build it once per run (the
// release build, and the end-to-end test build, `-tags e2e`, whose local
// fake tailnet serves over HTTPS on 127.0.0.1, D29), run it as its own
// process, and talk to what it serves over real HTTP, or check the binary
// itself. The store's own state (adding an app, listing apps) is reached
// only through its GraphQL API, as any client reaches it; the steps add no
// way into the store. Programs the binary drives, such as claude and
// systemctl for humhive install, are stand-ins on PATH.
//
// The suite checks requirements, not coverage, so it doesn't count toward
// the 100% (rake go:cover leaves quality/ out; Testing levels in
// docs/code-design.md).
package quality

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/require"
)

func TestQuality(t *testing.T) {
	suite := godog.TestSuite{
		Name:                "humhive-quality",
		ScenarioInitializer: initializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"."},
			Strict:   true,
			TestingT: t,
			// Scenarios tagged @pending are written but not built yet; the
			// slice that builds one removes the tag.
			Tags: "~@pending",
		},
	}
	require.Zero(t, suite.Run(), "the quality scenarios failed")
}

// binaries is where the run's humhive builds go, removed after the run.
var binaries string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "humhive-quality-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// Other users may need to run them (humhive install as someone else,
	// when the suite runs as root).
	os.Chmod(dir, 0o755)
	binaries = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// A build of humhive, built the first time a scenario needs it.
type build struct {
	name string
	tags []string
	once sync.Once
	path string
	err  error
}

var (
	// release is humhive as it's released: no build tags.
	release = &build{name: "humhive"}
	// e2e is the end-to-end test build, which serves on a local fake
	// tailnet (internal/fake.LocalTailnet).
	e2e = &build{name: "humhive-e2e", tags: []string{"e2e"}}
)

// binary builds b, once per run, and returns its path.
func (b *build) binary() (string, error) {
	b.once.Do(func() {
		path := filepath.Join(binaries, b.name)
		args := []string{"build", "-o", path}
		if len(b.tags) > 0 {
			args = append(args, "-tags", strings.Join(b.tags, ","))
		}
		cmd := exec.Command("go", append(args, "github.com/grantspeelman/humhive/cmd/humhive")...)
		if out, err := cmd.CombinedOutput(); err != nil {
			b.err = fmt.Errorf("go %v: %v\n%s", args, err, out)
			return
		}
		b.path = path
	})
	return b.path, b.err
}

// world is one scenario's state: the store it started, what the last step
// was answered, and what to clean up after it.
type world struct {
	// store is the humhive serve the scenario started, if any.
	store *server
	// apps are the apps the scenario added, by title.
	apps map[string]app
	// answers are the answers the last step got, and bare the answers to
	// the same requests sent with no cookies, when a step compares them.
	answers []answer
	bare    []answer
	// jar is the Cookie header of a browser's cookie jar an app filled.
	jar string
	// run is the last command the scenario ran, once it has finished.
	run *finished
	// cleanups run after the scenario, last first.
	cleanups []func()
	// install is the laptop humhive install runs on, and proxy the
	// recording proxy the store reaches the internet through.
	install *installation
	proxy   *recordingProxy
	// home is a home directory a Given step set up for the humhive the
	// When step runs.
	home string
	// dataHome is the data directory (XDG_DATA_HOME) of an older store's
	// database a Given step wrote, and older that database's apps' pages,
	// by title.
	dataHome string
	older    map[string]string
}

// temp returns a new directory for the scenario, removed after it.
func (w *world) temp(pattern string) (string, error) {
	dir, err := os.MkdirTemp("", "humhive-quality-"+pattern)
	if err != nil {
		return "", err
	}
	w.cleanups = append(w.cleanups, func() { os.RemoveAll(dir) })
	return dir, nil
}

func initializeScenario(sc *godog.ScenarioContext) {
	w := &world{apps: map[string]app{}}
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		for i := len(w.cleanups) - 1; i >= 0; i-- {
			w.cleanups[i]()
		}
		return ctx, err
	})
	w.storeSteps(sc)
	w.binarySteps(sc)
	w.installSteps(sc)
}
