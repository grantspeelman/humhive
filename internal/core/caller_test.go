package core_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
)

var (
	gman = core.Person{Login: "gman@example.com", Name: "Gman"}
	sam  = core.Person{Login: "sam@example.com", Name: "Sam"}
)

// onTailnet is the test's context with p calling over the tailnet.
func onTailnet(t *testing.T, p core.Person) context.Context {
	return core.WithCaller(t.Context(), core.Caller{Person: p})
}

func TestCallerOf(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
		want core.Caller
		err  error
	}{
		{"no caller", t.Context(), core.Caller{}, core.ErrUnidentified},
		{"a tailnet caller without a login", onTailnet(t, core.Person{Name: "Tagged"}), core.Caller{}, core.ErrUnidentified},
		{"on the laptop", onLaptop(t), core.Caller{Loopback: true}, nil},
		{"on the tailnet", onTailnet(t, sam), core.Caller{Person: sam}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := core.CallerOf(tt.ctx)

			assert.Equal(t, tt.want, got)
			assert.ErrorIs(t, err, tt.err)
		})
	}
	assert.EqualError(t, core.ErrUnidentified, "the store can't tell who you are")
}

func TestMe(t *testing.T) {
	service, _ := newService(t)
	laptop := core.Me{Person: core.Person{Name: core.LaptopName}, Admin: true}
	check := func(when string, ctx context.Context, want core.Me) {
		t.Helper()
		got, err := service.Me(ctx)
		assert.NoError(t, err, "%s: Me()", when)
		assert.Equal(t, want, got, "%s: Me()", when)
	}

	// Before the store has joined, there's no admin login: the laptop's
	// caller is the admin all the same, and no one on the tailnet is.
	check("on the laptop, before the join", onLaptop(t), laptop)
	check("Gman, before the join", onTailnet(t, gman), core.Me{Person: gman})

	require.NoError(t, service.Joined(t.Context(), gman))

	check("on the laptop", onLaptop(t), core.Me{Person: gman, Admin: true})
	check("Gman", onTailnet(t, gman), core.Me{Person: gman, Admin: true})
	check("Sam", onTailnet(t, sam), core.Me{Person: sam})
	// The login decides, not the name.
	check("someone else named Gman", onTailnet(t, core.Person{Login: "other@example.com", Name: "Gman"}),
		core.Me{Person: core.Person{Login: "other@example.com", Name: "Gman"}})
	// Without a display name, the login is shown.
	check("a caller without a name", onTailnet(t, core.Person{Login: "kim@example.com"}),
		core.Me{Person: core.Person{Login: "kim@example.com", Name: "kim@example.com"}})
}

func TestMeTellsNothingToACallerItCantTell(t *testing.T) {
	service, _ := newService(t)
	require.NoError(t, service.Joined(t.Context(), gman))

	for name, ctx := range map[string]context.Context{
		"no caller":                         t.Context(),
		"a tailnet caller without a login":  onTailnet(t, core.Person{}),
		"a tailnet caller with only a name": onTailnet(t, core.Person{Name: "Gman"}),
	} {
		got, err := service.Me(ctx)
		assert.ErrorIs(t, err, core.ErrUnidentified, "%s: Me()", name)
		assert.Zero(t, got, "%s: Me()", name)
	}
}

func TestMeReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Me(onLaptop(t))

	assert.Error(t, err, "Me() on a closed store, want the store's error")
	assert.NotErrorIs(t, err, core.ErrUnidentified)
}

func TestTheFirstLoginToJoinIsTheAdminForGood(t *testing.T) {
	service, store := newService(t)

	for _, owner := range []core.Person{gman, sam, {}} {
		require.NoError(t, service.Joined(t.Context(), owner))
	}

	admin, err := store.Admin(t.Context())
	require.NoError(t, err)
	assert.Equal(t, gman, admin, "admin, want Gman, the first to join")
}

func TestJoinedRecordsTheLoginWhenThereIsNoName(t *testing.T) {
	service, store := newService(t)

	require.NoError(t, service.Joined(t.Context(), core.Person{Login: "gman@example.com"}))

	admin, _ := store.Admin(t.Context())
	assert.Equal(t, core.Person{Login: "gman@example.com", Name: "gman@example.com"}, admin, "admin, want the login as the name too")
}

func TestJoinedReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	assert.Error(t, service.Joined(t.Context(), gman), "Joined() on a closed store")
}

func TestAppsDeployedOnTheLaptopGoToTheAdmin(t *testing.T) {
	service, _ := newService(t)
	before, err := service.Deploy(onLaptop(t), []byte("<title>Before</title>"))
	require.NoError(t, err)
	assert.Zero(t, before.Owner, "owner of an app deployed before the join, want no one yet")

	require.NoError(t, service.Joined(t.Context(), gman))
	after, err := service.Deploy(onLaptop(t), []byte("<title>After</title>"))
	require.NoError(t, err)

	assert.Equal(t, gman, after.Owner, "owner of an app deployed on the laptop, want the admin")
	app, _ := service.App(onLaptop(t), "before")
	assert.Equal(t, gman, app.Owner, "owner of the app deployed before the join, want the admin")
}

func TestAnAppBelongsToTheTailnetCallerWhoDeploysIt(t *testing.T) {
	service, _ := newService(t)
	require.NoError(t, service.Joined(t.Context(), gman))

	app, err := service.Deploy(onTailnet(t, core.Person{Login: "sam@example.com"}), []byte("<title>Todo</title>"))

	require.NoError(t, err)
	assert.Equal(t, core.Person{Login: "sam@example.com", Name: "sam@example.com"}, app.Owner, "Deploy()")
	got, _ := service.App(onLaptop(t), "todo")
	assert.Equal(t, app.Owner, got.Owner, "the stored app's owner")
}

func TestACallerItCantTellCantDeploy(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Deploy(onTailnet(t, core.Person{}), []byte("<title>Todo</title>"))

	assert.ErrorIs(t, err, core.ErrUnidentified)
	apps, _ := service.Apps(onLaptop(t))
	assert.Empty(t, apps, "Apps(), want none added")
}

// Each time the node comes up, it's asked to serve every app's port.
func TestJoinedServesEveryAppsPort(t *testing.T) {
	before, store := newService(t)
	for _, doc := range []string{"<title>Todo</title>", "<title>Notes</title>"} {
		deploy(t, before, doc)
	}
	// The store starts again, on a node that serves nothing yet.
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service := core.NewService(store, &fake.Clock{}, &fake.IDs{}, tailnet)

	require.NoError(t, service.Joined(t.Context(), gman))

	assert.True(t, tailnet.Serves(8400), "after Joined, port 8400 should be served")
	assert.True(t, tailnet.Serves(8401), "after Joined, port 8401 should be served")
	assert.False(t, tailnet.Serves(8402), "after Joined, port 8402 shouldn't be served")
}

func TestJoinedReportsAFailureToListTheApps(t *testing.T) {
	_, store := newService(t)
	service := core.NewService(failingList{store}, &fake.Clock{}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain))

	assert.ErrorIs(t, service.Joined(t.Context(), gman), errList, "Joined(), want the store's error")
}
