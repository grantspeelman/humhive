//go:build !e2e

package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A released humhive (built without -tags e2e) mustn't contain the fakes
// or httptest, which the e2e build uses for its local tailnet (D29), so it
// can't be pointed at them. Nor may it contain test-only code: testify
// (ADR 0033) or the storetest wiring.
func TestTheReleaseBuildHasNoTestCode(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	require.NoError(t, err, "go list -deps: %s", out)
	for _, dep := range strings.Fields(string(out)) {
		assert.NotEqual(t, "net/http/httptest", dep, "only the e2e build may use httptest")
		assert.False(t, strings.HasSuffix(dep, "/internal/fake"), "humhive depends on %s, which only the e2e build may use", dep)
		assert.False(t, strings.HasSuffix(dep, "/internal/storetest"), "humhive depends on %s, which only tests may use", dep)
		assert.False(t, strings.HasPrefix(dep, "github.com/stretchr/testify"), "humhive depends on %s, which only tests may use", dep)
	}
	assert.Contains(t, string(out), "/internal/cli", "want humhive's packages")
}
