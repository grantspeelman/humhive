//go:build e2e

package cli

import (
	"io"
	"testing"

	"github.com/grantspeelman/humhive/internal/fake"
)

func TestTheE2EBuildUsesTheLocalTailnet(t *testing.T) {
	node := realTailnet("/state/humhive/tsnet", io.Discard)

	if _, ok := node.(*fake.LocalTailnet); !ok || node.Domain() != "" {
		t.Errorf("newTailnet = %#v, want a local tailnet that hasn't joined yet", node)
	}
}
