//go:build e2e

package cli

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/fake"
)

func TestTheE2EBuildUsesTheLocalTailnet(t *testing.T) {
	node := realTailnet("/state/humhive/tsnet", io.Discard)

	require.IsType(t, &fake.LocalTailnet{}, node)
	assert.Empty(t, node.Domain(), "a local tailnet that hasn't joined yet has no domain")
}
