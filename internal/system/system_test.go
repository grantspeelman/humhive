package system_test

import (
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/system"
)

func TestClockIsNowInUTC(t *testing.T) {
	before := time.Now()
	got := system.Clock{}.Now()
	after := time.Now()

	if got.Before(before) || got.After(after) {
		t.Errorf("Now() = %v, want between %v and %v", got, before, after)
	}
	if got.Location() != time.UTC {
		t.Errorf("Now() is in %v, want UTC", got.Location())
	}
}

func TestIDsAreLongAndDifferent(t *testing.T) {
	a, b := system.IDs{}.NewID(), system.IDs{}.NewID()

	if len(a) != 26 {
		t.Errorf("NewID() = %q, want 26 characters", a)
	}
	if a == b {
		t.Errorf("two NewID() calls both returned %q", a)
	}
}
