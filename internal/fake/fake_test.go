package fake_test

import (
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/fake"
)

func TestClockReturnsItsTime(t *testing.T) {
	when := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	clock := &fake.Clock{T: when}

	if got := clock.Now(); !got.Equal(when) {
		t.Errorf("Now() = %v, want %v", got, when)
	}
}

func TestIDsCountUp(t *testing.T) {
	var ids fake.IDs

	for _, want := range []string{"id-1", "id-2", "id-3"} {
		if got := ids.NewID(); got != want {
			t.Errorf("NewID() = %q, want %q", got, want)
		}
	}
}
