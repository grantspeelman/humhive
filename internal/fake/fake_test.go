package fake_test

import (
	"errors"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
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

func TestStoreAPIDeploysAndLists(t *testing.T) {
	var store fake.StoreAPI

	if apps, err := store.Apps(t.Context()); err != nil || len(apps) != 0 {
		t.Errorf("Apps on an empty store = %v, %v; want none", apps, err)
	}
	for _, html := range []string{"one", "two"} {
		if _, err := store.Deploy(t.Context(), []byte(html)); err != nil {
			t.Fatal(err)
		}
	}

	apps, err := store.Apps(t.Context())
	want := []mcpserver.App{
		{Slug: "app-1", Name: "App 1", Link: "http://localhost:4747/apps/app-1/"},
		{Slug: "app-2", Name: "App 2", Link: "http://localhost:4747/apps/app-2/"},
	}
	if err != nil || len(apps) != 2 || apps[0] != want[0] || apps[1] != want[1] {
		t.Errorf("Apps = %+v, %v; want %+v", apps, err, want)
	}
	if len(store.Deployed) != 2 || string(store.Deployed[1]) != "two" {
		t.Errorf("Deployed = %q, want both files", store.Deployed)
	}
}

func TestStoreAPIFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	store := fake.StoreAPI{Err: boom}

	if _, err := store.Deploy(t.Context(), []byte("x")); err != boom {
		t.Errorf("Deploy = %v, want Err", err)
	}
	if _, err := store.Apps(t.Context()); err != boom {
		t.Errorf("Apps = %v, want Err", err)
	}
	if len(store.Deployed) != 0 {
		t.Errorf("Deployed = %q, want nothing", store.Deployed)
	}
}
