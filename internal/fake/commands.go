package fake

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"sync"
)

// Commands stands in for install.Commands, the programs `humhive install`
// runs (claude and systemctl), so its tests never run them. It records each
// command line it's asked to run and answers from Results. The zero value
// finds every program and runs every command successfully, printing
// nothing.
type Commands struct {
	// Missing are the programs LookPath doesn't find.
	Missing []string
	// Results are the answers to command lines, keyed by the program and
	// its arguments joined with spaces ("claude mcp add ..."). A command
	// line that isn't there succeeds, printing nothing.
	Results map[string]Result

	mu  sync.Mutex
	ran []string
}

// Result is what a command prints, and its error (nil if it exits 0).
type Result struct {
	Output string
	Err    error
}

// LookPath finds every program but the Missing ones, in /usr/bin.
func (c *Commands) LookPath(name string) (string, error) {
	if slices.Contains(c.Missing, name) {
		return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	return "/usr/bin/" + name, nil
}

// Run records the command line and answers it from Results.
func (c *Commands) Run(_ context.Context, name string, args ...string) (string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	c.mu.Lock()
	c.ran = append(c.ran, line)
	c.mu.Unlock()
	r := c.Results[line]
	return r.Output, r.Err
}

// Ran returns the command lines run so far, in order.
func (c *Commands) Ran() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.ran)
}
