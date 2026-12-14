//go:build !e2e

package cli

import (
	"io"
	"testing"

	"github.com/grantspeelman/humhive/internal/tailnet"
)

func TestTheRealTailnetIsTsnet(t *testing.T) {
	node := realTailnet("/state/humhive/tsnet", io.Discard)

	if _, ok := node.(*tailnet.Node); !ok || node.Domain() != "" {
		t.Errorf("newTailnet = %#v, want a tsnet node that hasn't joined yet", node)
	}
}
