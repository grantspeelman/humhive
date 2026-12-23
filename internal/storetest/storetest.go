// Package storetest sets up the store for other packages' tests: the real
// core service over an empty in-memory SQLite store, with fakes for the
// clock, the IDs and the tailnet, and a browser's full cookie jar. Only
// tests import it.
package storetest

import (
	"fmt"
	"strings"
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

// FullCookieJar is the Cookie header of a browser whose jar for the site
// is full, as an app on the tailnet can make it (ADR 0029): 180 cookies,
// the most Chromium and Firefox keep per site, each a name and value of
// 4096 bytes, the most they take. It's about 720 KiB.
func FullCookieJar() string {
	cookies := make([]string, 180)
	for i := range cookies {
		name := fmt.Sprintf("flood%03d", i)
		cookies[i] = name + "=" + strings.Repeat("x", 4096-len(name))
	}
	return strings.Join(cookies, "; ")
}
