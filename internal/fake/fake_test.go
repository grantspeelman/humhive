package fake_test

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
)

func TestClockReturnsItsTime(t *testing.T) {
	when := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	clock := &fake.Clock{T: when}

	assert.WithinDuration(t, when, clock.Now(), 0)
}

func TestIDsCountUp(t *testing.T) {
	var ids fake.IDs

	for _, want := range []string{"id-1", "id-2", "id-3"} {
		assert.Equal(t, want, ids.NewID())
	}
}

// deployTwo deploys two new apps, "one" and "two", to store.
func deployTwo(t *testing.T, store *fake.StoreAPI) {
	t.Helper()
	for _, html := range []string{"one", "two"} {
		_, err := store.Deploy(t.Context(), []byte(html), "")
		require.NoError(t, err)
	}
}

func TestStoreAPIDeploysAndLists(t *testing.T) {
	var store fake.StoreAPI

	apps, err := store.Apps(t.Context())
	require.NoError(t, err)
	assert.Empty(t, apps, "Apps on an empty store")
	deployTwo(t, &store)

	apps, err = store.Apps(t.Context())
	want := []mcpserver.App{
		{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"},
		{Slug: "app-2", Name: "App 2", Link: "https://humhive.tail-test.ts.net/apps/app-2/"},
	}
	require.NoError(t, err)
	assert.Equal(t, want, apps)
	require.Len(t, store.Deployed, 2, "Deployed, want both files")
	assert.Equal(t, "two", string(store.Deployed[1]))
}

func TestStoreAPIHasNoLinksBeforeJoiningTheTailnet(t *testing.T) {
	store := fake.StoreAPI{NotJoined: true}

	app, err := store.Deploy(t.Context(), []byte("one"), "")
	apps, _ := store.Apps(t.Context())

	want := mcpserver.App{Slug: "app-1", Name: "App 1"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Deploy, want no link")
	assert.Equal(t, []mcpserver.App{want}, apps, "Apps, want no link")
}

func TestStoreAPIFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	store := fake.StoreAPI{Err: boom}

	_, err := store.Deploy(t.Context(), []byte("x"), "")
	assert.Same(t, boom, err, "Deploy")
	_, err = store.Apps(t.Context())
	assert.Same(t, boom, err, "Apps")
	_, err = store.Remove(t.Context(), "app-1")
	assert.Same(t, boom, err, "Remove")
	assert.Empty(t, store.Deployed)
}

func TestStoreAPIUpdatesAnAppAndKeepsItsVersions(t *testing.T) {
	var store fake.StoreAPI
	deployTwo(t, &store)

	app, err := store.Deploy(t.Context(), []byte("one again"), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Deploy with a slug")
	apps, _ := store.Apps(t.Context())
	require.Len(t, apps, 2, "Apps, want the two apps")
	assert.Equal(t, want, apps[0], "Apps, want app-1 first")
	assert.Equal(t, [][]byte{[]byte("one"), []byte("one again")}, store.Versions("app-1"))
	assert.Len(t, store.Deployed, 3, "Deployed, want all three files")
}

func TestStoreAPIUpdateOfAnUnknownSlug(t *testing.T) {
	var store fake.StoreAPI

	_, err := store.Deploy(t.Context(), []byte("one"), "nope")

	assert.Same(t, mcpserver.ErrNoAppToUpdate, err, "Deploy with an unknown slug")
	apps, _ := store.Apps(t.Context())
	assert.Empty(t, apps)
	assert.Empty(t, store.Deployed)
	assert.Nil(t, store.Versions("nope"))
}

func TestStoreAPIRemovesAnApp(t *testing.T) {
	var store fake.StoreAPI
	deployTwo(t, &store)

	app, err := store.Remove(t.Context(), "app-1")

	want := mcpserver.App{Slug: "app-1", Name: "App 1", Link: "https://humhive.tail-test.ts.net/apps/app-1/"}
	require.NoError(t, err)
	assert.Equal(t, want, app, "Remove")
	apps, _ := store.Apps(t.Context())
	require.Len(t, apps, 1, "Apps, want only app-2")
	assert.Equal(t, "app-2", apps[0].Slug)
	assert.Nil(t, store.Versions("app-1"))
	_, err = store.Remove(t.Context(), "app-1")
	assert.Same(t, mcpserver.ErrNoSuchApp, err, "Remove again")
	// As in the real store, a removed app's slug is free again.
	next, _ := store.Deploy(t.Context(), []byte("three"), "")
	assert.Equal(t, "app-1", next.Slug, "the next app")
	assert.Equal(t, "App 1", next.Name, "the next app")
	next, _ = store.Deploy(t.Context(), []byte("four"), "")
	assert.Equal(t, "app-3", next.Slug, "the app after that")
}

func TestTailnetJoins(t *testing.T) {
	tailnet := fake.NewTailnet("")
	assert.Empty(t, tailnet.Domain(), "Domain() before joining")

	assert.Empty(t, tailnet.LoginLink(), "LoginLink() before any")
	tailnet.ShowLoginLink("https://login.example/a/1")
	assert.Equal(t, "https://login.example/a/1", tailnet.LoginLink())

	tailnet.Join(fake.TailnetDomain)

	assert.Equal(t, fake.TailnetDomain, tailnet.Domain(), "Domain() after joining")
	assert.Empty(t, tailnet.LoginLink(), "LoginLink() after joining")
	assert.Equal(t, "x.ts.net", fake.NewTailnet("x.ts.net").Domain())
}

func TestTailnetServeWaitsForItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.Same(t, context.Canceled, fake.NewTailnet("").Serve(ctx, nil))
}

func TestTailnetServeFailsWithErr(t *testing.T) {
	boom := errors.New("boom")
	tailnet := &fake.Tailnet{Err: boom}

	assert.Same(t, boom, tailnet.Serve(t.Context(), nil))
}

func TestCommandsRecordAndAnswer(t *testing.T) {
	boom := errors.New("boom")
	commands := &fake.Commands{
		Missing: []string{"systemctl"},
		Results: map[string]fake.Result{"claude mcp remove humhive": {Output: "not there", Err: boom}},
	}

	path, err := commands.LookPath("claude")
	require.NoError(t, err)
	assert.Equal(t, "/usr/bin/claude", path)
	_, err = commands.LookPath("systemctl")
	assert.ErrorIs(t, err, exec.ErrNotFound)
	out, err := commands.Run(t.Context(), "claude", "mcp", "remove", "humhive")
	assert.Same(t, boom, err, "Run(scripted), want the script's answer")
	assert.Equal(t, "not there", out, "Run(scripted), want the script's answer")
	out, err = commands.Run(t.Context(), "systemctl", "--user", "daemon-reload")
	require.NoError(t, err)
	assert.Empty(t, out, "Run(unscripted)")
	assert.Equal(t, []string{"claude mcp remove humhive", "systemctl --user daemon-reload"}, commands.Ran())
}
