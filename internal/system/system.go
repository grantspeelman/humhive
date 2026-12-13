// Package system holds the real adapters for core.Clock and core.IDs: the
// system clock and random IDs. Tests use internal/fake instead.
package system

import (
	"crypto/rand"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
)

// Clock is the system clock, in UTC.
type Clock struct{}

var _ core.Clock = Clock{}

// Now returns the current time in UTC.
func (Clock) Now() time.Time { return time.Now().UTC() }

// IDs makes random IDs.
type IDs struct{}

var _ core.IDs = IDs{}

// NewID returns a random ID (26 base32 characters, 128 bits).
func (IDs) NewID() string { return rand.Text() }
