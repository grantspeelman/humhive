package core_test

import (
	"context"
	"errors"
	"testing"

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
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Errorf("CallerOf() = %+v, %v; want %+v, %v", got, err, tt.want, tt.err)
			}
		})
	}
	if got, want := core.ErrUnidentified.Error(), "the store can't tell who you are"; got != want {
		t.Errorf("ErrUnidentified = %q, want %q", got, want)
	}
}

func TestMe(t *testing.T) {
	service, _ := newService(t)
	laptop := core.Me{Person: core.Person{Name: core.LaptopName}, Admin: true}
	check := func(when string, ctx context.Context, want core.Me) {
		t.Helper()
		if got, err := service.Me(ctx); err != nil || got != want {
			t.Errorf("%s: Me() = %+v, %v; want %+v", when, got, err, want)
		}
	}

	// Before the store has joined, there's no admin login: the laptop's
	// caller is the admin all the same, and no one on the tailnet is.
	check("on the laptop, before the join", onLaptop(t), laptop)
	check("Gman, before the join", onTailnet(t, gman), core.Me{Person: gman})

	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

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
	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

	for name, ctx := range map[string]context.Context{
		"no caller":                         t.Context(),
		"a tailnet caller without a login":  onTailnet(t, core.Person{}),
		"a tailnet caller with only a name": onTailnet(t, core.Person{Name: "Gman"}),
	} {
		if got, err := service.Me(ctx); !errors.Is(err, core.ErrUnidentified) || got != (core.Me{}) {
			t.Errorf("%s: Me() = %+v, %v; want ErrUnidentified", name, got, err)
		}
	}
}

func TestMeReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	if _, err := service.Me(onLaptop(t)); err == nil || errors.Is(err, core.ErrUnidentified) {
		t.Errorf("Me() on a closed store: error = %v, want the store's error", err)
	}
}

func TestTheFirstLoginToJoinIsTheAdminForGood(t *testing.T) {
	service, store := newService(t)

	for _, owner := range []core.Person{gman, sam, {}} {
		if err := service.Joined(t.Context(), owner); err != nil {
			t.Fatal(err)
		}
	}

	if admin, err := store.Admin(t.Context()); err != nil || admin != gman {
		t.Errorf("admin = %+v, %v; want Gman, the first to join", admin, err)
	}
}

func TestJoinedRecordsTheLoginWhenThereIsNoName(t *testing.T) {
	service, store := newService(t)

	if err := service.Joined(t.Context(), core.Person{Login: "gman@example.com"}); err != nil {
		t.Fatal(err)
	}

	if admin, _ := store.Admin(t.Context()); admin != (core.Person{Login: "gman@example.com", Name: "gman@example.com"}) {
		t.Errorf("admin = %+v, want the login as the name too", admin)
	}
}

func TestJoinedReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	if err := service.Joined(t.Context(), gman); err == nil {
		t.Error("Joined() on a closed store: no error")
	}
}

func TestAppsDeployedOnTheLaptopGoToTheAdmin(t *testing.T) {
	service, _ := newService(t)
	before, err := service.Deploy(onLaptop(t), []byte("<title>Before</title>"))
	if err != nil {
		t.Fatal(err)
	}
	if before.Owner != (core.Person{}) {
		t.Errorf("an app deployed before the join is owned by %+v, want no one yet", before.Owner)
	}

	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}
	after, err := service.Deploy(onLaptop(t), []byte("<title>After</title>"))
	if err != nil {
		t.Fatal(err)
	}

	if after.Owner != gman {
		t.Errorf("an app deployed on the laptop is owned by %+v, want the admin", after.Owner)
	}
	if app, _ := service.App(onLaptop(t), "before"); app.Owner != gman {
		t.Errorf("the app deployed before the join is owned by %+v, want the admin", app.Owner)
	}
}

func TestAnAppBelongsToTheTailnetCallerWhoDeploysIt(t *testing.T) {
	service, _ := newService(t)
	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

	app, err := service.Deploy(onTailnet(t, core.Person{Login: "sam@example.com"}), []byte("<title>Todo</title>"))

	if want := (core.Person{Login: "sam@example.com", Name: "sam@example.com"}); err != nil || app.Owner != want {
		t.Errorf("Deploy() = %+v, %v; want it owned by %+v", app, err, want)
	}
	if got, _ := service.App(onLaptop(t), "todo"); got.Owner != app.Owner {
		t.Errorf("the stored app is owned by %+v, want %+v", got.Owner, app.Owner)
	}
}

func TestACallerItCantTellCantDeploy(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Deploy(onTailnet(t, core.Person{}), []byte("<title>Todo</title>"))

	if !errors.Is(err, core.ErrUnidentified) {
		t.Errorf("Deploy() error = %v, want ErrUnidentified", err)
	}
	if apps, _ := service.Apps(onLaptop(t)); len(apps) != 0 {
		t.Errorf("Apps() = %+v, want none added", apps)
	}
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

	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}

	if !tailnet.Serves(8400) || !tailnet.Serves(8401) || tailnet.Serves(8402) {
		t.Error("after Joined: want ports 8400 and 8401 served, and only those")
	}
}

func TestJoinedReportsAFailureToListTheApps(t *testing.T) {
	_, store := newService(t)
	service := core.NewService(failingList{store}, &fake.Clock{}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain))

	if err := service.Joined(t.Context(), gman); !errors.Is(err, errList) {
		t.Errorf("Joined() = %v, want the store's error", err)
	}
}
