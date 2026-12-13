// Package fake holds the fakes for core.Clock and core.IDs: fixed values,
// so tests and the godog scenarios repeat exactly.
package fake

import (
	"fmt"
	"sync"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
)

// Clock always says it's T.
type Clock struct {
	T time.Time
}

var _ core.Clock = (*Clock)(nil)

// Now returns T.
func (c *Clock) Now() time.Time { return c.T }

// IDs returns "id-1", "id-2", ... in order. The zero value is ready to use.
type IDs struct {
	mu   sync.Mutex
	next int
}

var _ core.IDs = (*IDs)(nil)

// NewID returns the next ID.
func (i *IDs) NewID() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.next++
	return fmt.Sprintf("id-%d", i.next)
}
