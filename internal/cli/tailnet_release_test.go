//go:build !e2e

package cli

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/tailnet"
)

func TestTheRealTailnetIsTsnet(t *testing.T) {
	node := realTailnet("/state/humhive/tsnet", io.Discard)

	require.IsType(t, &tailnet.Node{}, node)
	assert.Empty(t, node.Domain(), "a tsnet node that hasn't joined yet has no domain")
}
