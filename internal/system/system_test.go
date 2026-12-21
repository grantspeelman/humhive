package system_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/grantspeelman/humhive/internal/system"
)

func TestClockIsNowInUTC(t *testing.T) {
	before := time.Now()
	got := system.Clock{}.Now()
	after := time.Now()

	assert.WithinRange(t, got, before, after)
	assert.Same(t, time.UTC, got.Location())
}

func TestIDsAreLongAndDifferent(t *testing.T) {
	a, b := system.IDs{}.NewID(), system.IDs{}.NewID()

	assert.Len(t, a, 26)
	assert.NotEqual(t, a, b, "two NewID() calls")
}
