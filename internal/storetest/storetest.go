// Package storetest sets up the store for other packages' tests: the real
// core service over an empty in-memory SQLite store, with fakes for the
// clock, the IDs and the tailnet. Only tests import it.
package storetest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

// NewService returns a service over an empty in-memory store, closed when
// the test ends, whose clock reads now and which runs on tailnet. It
// returns the store too.
func NewService(t testing.TB, now time.Time, tailnet *fake.Tailnet) (*core.Service, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet), store
}
