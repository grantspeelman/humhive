// Package fake holds the fakes for the ports:
//
//   - core.Clock and core.IDs, with fixed values so tests and the godog
//     scenarios repeat exactly;
//   - core.Tailnet: Tailnet, a tailnet in memory that is also the fake of
//     Tailscale's WhoIs (who is calling), records the app ports it's asked
//     to serve, and keeps the devices on it and whether it gives out HTTPS
//     certificates; and LocalTailnet, a tailnet on this machine for the
//     end-to-end test build, which gives each app port loopback ports of its
//     own, where every caller is its Owner, but on a second address for a
//     FamilyMember, and where a device joins through a page of its own;
//   - mcpserver.Store: StoreAPI, the store as `humhive mcp` sees it;
//   - install.Commands: Commands, the programs `humhive install` runs.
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
