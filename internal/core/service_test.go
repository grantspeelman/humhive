package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

var now = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

// deploy adds an app from doc, deployed on the store's laptop.
func deploy(t *testing.T, service *core.Service, doc string) {
	t.Helper()
	if _, err := service.Deploy(onLaptop(t), []byte(doc)); err != nil {
		t.Fatal(err)
	}
}

// onLaptop is the test's context with a caller on the store's laptop (the
// loopback listener), who deploys as the admin.
func onLaptop(t *testing.T) context.Context {
	return core.WithCaller(t.Context(), core.Caller{Loopback: true})
}

// newService returns a Service over an empty in-memory store, and the store.
func newService(t *testing.T) (*core.Service, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain)), store
}

func TestDeployNamesTheAppAfterItsTitle(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")

	app, err := service.Deploy(onLaptop(t), doc)
	if err != nil {
		t.Fatal(err)
	}

	// The HTML is stored as uploaded.
	want := core.App{ID: "id-1", Slug: "todo-list", Name: "Todo list", HTML: doc, CreatedAt: now}
	if app.ID != want.ID || app.Slug != want.Slug || app.Name != want.Name ||
		string(app.HTML) != string(want.HTML) || !app.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("Deploy() = %+v, want %+v", app, want)
	}
	got, err := service.App(onLaptop(t), "todo-list")
	if err != nil || string(got.HTML) != string(doc) {
		t.Errorf("App(todo-list) = %q, %v; want the HTML as uploaded", got.HTML, err)
	}
}

func TestPageLinksTheManifestAndIcon(t *testing.T) {
	service, _ := newService(t)
	doc := []byte("<html><head><title>Todo list</title></head><h1>Todo</h1>")
	if _, err := service.Deploy(onLaptop(t), doc); err != nil {
		t.Fatal(err)
	}

	page, err := service.Page(onLaptop(t), 8400)
	if err != nil {
		t.Fatal(err)
	}

	// The page links to the app's manifest and icon, for the Home Screen.
	want := `<html><head><link rel="manifest" href="manifest.webmanifest">` +
		`<link rel="apple-touch-icon" href="icon-192.png"><title>Todo list</title></head><h1>Todo</h1>`
	if string(page) != want {
		t.Errorf("Page(todo-list) = %q, want %q", page, want)
	}
	// The stored HTML stays as uploaded, so nothing is injected twice.
	app, err := service.App(onLaptop(t), "todo-list")
	if err != nil || string(app.HTML) != string(doc) {
		t.Errorf("App(todo-list).HTML = %q, %v; want the HTML as uploaded", app.HTML, err)
	}
	if again, err := service.Page(onLaptop(t), 8400); err != nil || string(again) != want {
		t.Errorf("Page(todo-list) again = %q, %v; want %q", again, err, want)
	}
}

func TestDeployAddsASuffixForATakenSlug(t *testing.T) {
	service, _ := newService(t)
	ctx := onLaptop(t)

	var slugs []string
	for _, doc := range []string{
		"<title>Todo</title>",
		"<title>Todo</title>",
		"<title>todo!</title>",
		"<title>Todo 2</title>", // todo-2 is taken by now
	} {
		app, err := service.Deploy(ctx, []byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		slugs = append(slugs, app.Slug)
	}

	want := []string{"todo", "todo-2", "todo-3", "todo-2-2"}
	for i := range want {
		if slugs[i] != want[i] {
			t.Fatalf("slugs = %q, want %q", slugs, want)
		}
	}
}

func TestDeployWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)

	for _, doc := range []string{"<h1>No title</h1>", "<title> </title>"} {
		_, err := service.Deploy(onLaptop(t), []byte(doc))

		if !errors.Is(err, core.ErrNoTitle) {
			t.Errorf("Deploy(%q) error = %v, want ErrNoTitle", doc, err)
		}
	}
	if msg := core.ErrNoTitle.Error(); !strings.Contains(msg, "add one") || !strings.Contains(msg, "<title>") {
		t.Errorf("ErrNoTitle = %q, want it to ask for a <title>", msg)
	}
	apps, err := service.Apps(onLaptop(t))
	if err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %v, %v; want none added", apps, err)
	}
}

func TestDeployReportsAStoreFailure(t *testing.T) {
	// From the tailnet, the owner is the caller, so the first to fail is
	// the add; on the laptop, it's reading the admin.
	for name, ctx := range map[string]context.Context{"tailnet": onTailnet(t, sam), "laptop": onLaptop(t)} {
		service, store := newService(t)
		store.Close()

		_, err := service.Deploy(ctx, []byte("<title>Todo</title>"))

		if err == nil || errors.Is(err, core.ErrSlugTaken) {
			t.Errorf("Deploy() %s on a closed store: error = %v, want the store's error", name, err)
		}
	}
}

func TestAppsListsOldestFirst(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>B</title>", "<title>A</title>"} {
		deploy(t, service, doc)
	}

	apps, err := service.Apps(onLaptop(t))
	if err != nil {
		t.Fatal(err)
	}

	if len(apps) != 2 || apps[0].Name != "B" || apps[1].Name != "A" {
		t.Errorf("Apps() = %+v, want B then A", apps)
	}
}

func TestAppIsNotFoundForAnUnknownSlug(t *testing.T) {
	service, _ := newService(t)

	_, err := service.App(onLaptop(t), "nope")

	if !errors.Is(err, core.ErrNotFound) {
		t.Errorf("App(nope) error = %v, want ErrNotFound", err)
	}
}

func TestManifest(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Monthly Budget Tracker</title>")

	b, err := service.Manifest(onLaptop(t), 8400)
	if err != nil {
		t.Fatal(err)
	}

	var m struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		StartURL  string `json:"start_url"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("Manifest() = %s: %v", b, err)
	}
	// The app is the whole of its own origin.
	if m.ID != "/" || m.StartURL != m.ID ||
		m.Name != "Monthly Budget Tracker" || m.ShortName != "Monthly Budg" {
		t.Errorf("Manifest() = %s", b)
	}
}

func TestPageManifestAndIconAreNotFoundOnAPortWithNoApp(t *testing.T) {
	service, _ := newService(t)

	if _, err := service.Page(onLaptop(t), 8400); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Page(8400) error = %v, want ErrNotFound", err)
	}
	if _, err := service.Manifest(onLaptop(t), 8400); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Manifest(8400) error = %v, want ErrNotFound", err)
	}
	if _, err := service.Icon(onLaptop(t), 8400, 192); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Icon(8400, 192) error = %v, want ErrNotFound", err)
	}
}

func TestIcon(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	for _, size := range []int{192, 512} {
		b, err := service.Icon(onLaptop(t), 8400, size)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != size || cfg.Height != size {
			t.Errorf("Icon(todo, %d) = %dx%d PNG, %v; want %dx%d", size, cfg.Width, cfg.Height, err, size, size)
		}
	}
	for _, size := range []int{0, 180, 1024} {
		if _, err := service.Icon(onLaptop(t), 8400, size); !errors.Is(err, core.ErrNoIconSize) {
			t.Errorf("Icon(todo, %d) error = %v, want ErrNoIconSize", size, err)
		}
	}
}

func TestLinksAreOnTheTailnet(t *testing.T) {
	service, _ := newService(t)

	if got := service.Domain(); got != fake.TailnetDomain {
		t.Errorf("Domain() = %q, want %q", got, fake.TailnetDomain)
	}
	// An app opens at the root of its own port.
	if got, want := service.Link(core.App{Slug: "todo-list", Port: 8400}), "https://humhive.tail-test.ts.net:8400/"; got != want {
		t.Errorf("Link(port 8400) = %q, want %q", got, want)
	}
}

func TestNoLinkBeforeJoiningTheTailnet(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tailnet := fake.NewTailnet("")
	service := core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	if domain, link, login := service.Domain(), service.Link(core.App{Port: 8400}), service.LoginLink(); domain != "" || link != "" || login != "" {
		t.Errorf("before joining: Domain() = %q, Link(port 8400) = %q, LoginLink() = %q; want none", domain, link, login)
	}
	// The store waits for the owner's Tailscale login.
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	if got := service.LoginLink(); got != "https://login.tailscale.com/a/abc123" {
		t.Errorf("waiting for the login: LoginLink() = %q, want the link", got)
	}
	tailnet.Join("humhive.example.ts.net")
	if got, want := service.Link(core.App{Port: 8400}), "https://humhive.example.ts.net:8400/"; got != want {
		t.Errorf("after joining: Link(port 8400) = %q, want %q", got, want)
	}
	if got := service.LoginLink(); got != "" {
		t.Errorf("after joining: LoginLink() = %q, want none", got)
	}
}

func TestUpdateKeepsTheSlugAndLink(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")
	doc := []byte("<title>Shopping list</title><p>new")

	app, err := service.Update(onLaptop(t), "todo", doc)
	if err != nil {
		t.Fatal(err)
	}

	// The name follows the new <title>; the slug, ID and creation time stay.
	if app.ID != "id-1" || app.Slug != "todo" || app.Name != "Shopping list" || string(app.HTML) != string(doc) ||
		!app.CreatedAt.Equal(now) {
		t.Errorf("Update() = %+v, want id-1 todo, named Shopping list, created %v", app, now)
	}
	// It keeps its port, and so its link.
	if app.Port != 8400 {
		t.Errorf("Update() = %+v, want port 8400 kept", app)
	}
	if page, err := service.Page(onLaptop(t), 8400); err != nil || !strings.Contains(string(page), "<p>new") {
		t.Errorf("Page(8400) = %q, %v; want the new HTML", page, err)
	}
	if apps, err := service.Apps(onLaptop(t)); err != nil || len(apps) != 1 || apps[0].Name != "Shopping list" {
		t.Errorf("Apps() = %+v, %v; want only the updated app", apps, err)
	}
}

func TestUpdateOfAnUnknownSlugSaysHowToAddTheApp(t *testing.T) {
	service, _ := newService(t)

	_, err := service.Update(onLaptop(t), "nope", []byte("<title>Todo</title>"))

	if !errors.Is(err, core.ErrNoAppToUpdate) || !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Update(nope) error = %v, want ErrNoAppToUpdate, an ErrNotFound", err)
	}
	if want := "no app with that slug; omit slug to create one"; err == nil || err.Error() != want {
		t.Errorf("Update(nope) error = %v, want %q", err, want)
	}
	if apps, _ := service.Apps(onLaptop(t)); len(apps) != 0 {
		t.Errorf("Apps() = %+v, want none added", apps)
	}
}

func TestUpdateWithoutATitleAsksForOne(t *testing.T) {
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	_, err := service.Update(onLaptop(t), "todo", []byte("<h1>No title</h1>"))

	if !errors.Is(err, core.ErrNoTitle) {
		t.Errorf("Update() without a <title>: error = %v, want ErrNoTitle", err)
	}
	if app, err := service.App(onLaptop(t), "todo"); err != nil || app.Name != "Todo" {
		t.Errorf("App(todo) = %+v, %v; want it unchanged", app, err)
	}
}

func TestUpdateReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Update(onLaptop(t), "todo", []byte("<title>Todo</title>"))

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Update() on a closed store: error = %v, want the store's error", err)
	}
}

func TestRemoveTakesTheAppAway(t *testing.T) {
	service, _ := newService(t)
	for _, doc := range []string{"<title>Todo</title>", "<title>Notes</title>"} {
		deploy(t, service, doc)
	}

	app, err := service.Remove(onLaptop(t), "todo")

	if err != nil || app.Slug != "todo" || app.Name != "Todo" {
		t.Errorf("Remove(todo) = %+v, %v; want the removed app", app, err)
	}
	if apps, err := service.Apps(onLaptop(t)); err != nil || len(apps) != 1 || apps[0].Slug != "notes" {
		t.Errorf("Apps() = %+v, %v; want only notes", apps, err)
	}
	if _, err := service.Page(onLaptop(t), 8400); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Page(8400) after Remove() error = %v, want ErrNotFound", err)
	}
	if _, err := service.Remove(onLaptop(t), "todo"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(todo) again: error = %v, want ErrNotFound", err)
	}
}

// joinedWithSamsTodo returns a Service whose store has joined the tailnet as Gman, the
// admin, with an app titled Todo that Sam deployed from the tailnet.
func joinedWithSamsTodo(t *testing.T) *core.Service {
	t.Helper()
	service, _ := newService(t)
	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Deploy(onTailnet(t, sam), []byte("<title>Todo</title>")); err != nil {
		t.Fatal(err)
	}
	return service
}

func TestOnlyTheOwnerOrTheAdminUpdatesAnApp(t *testing.T) {
	doc := []byte("<title>Chores</title>")
	tests := []struct {
		name string
		ctx  func(t *testing.T) context.Context
	}{
		{"its owner", func(t *testing.T) context.Context { return onTailnet(t, sam) }},
		{"the admin on the tailnet", func(t *testing.T) context.Context { return onTailnet(t, gman) }},
		{"the admin on the laptop", onLaptop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Update(tt.ctx(t), "todo", doc)

			// The app stays Sam's, whoever updates it.
			if err != nil || app.Name != "Chores" || app.Owner != sam {
				t.Errorf("Update() = %+v, %v; want Chores, still Sam's", app, err)
			}
		})
	}
}

// samsTodoChangers are who may change Sam's app (joinedWithSamsTodo's),
// by name: Sam and the admin, on the tailnet and on the laptop.
var samsTodoChangers = map[string]func(t *testing.T) context.Context{
	"its owner":                func(t *testing.T) context.Context { return onTailnet(t, sam) },
	"the admin on the tailnet": func(t *testing.T) context.Context { return onTailnet(t, gman) },
	"the admin on the laptop":  onLaptop,
}

func TestOnlyTheOwnerOrTheAdminRemovesAnApp(t *testing.T) {
	for name, ctx := range samsTodoChangers {
		t.Run(name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Remove(ctx(t), "todo")

			if err != nil || app.Slug != "todo" {
				t.Errorf("Remove() = %+v, %v; want todo removed", app, err)
			}
		})
	}
}

func TestSomeoneElseCantChangeAnApp(t *testing.T) {
	service := joinedWithSamsTodo(t)
	kim := onTailnet(t, core.Person{Login: "kim@example.com", Name: "Kim"})
	// The login decides, not the name.
	notSam := onTailnet(t, core.Person{Login: "other@example.com", Name: "Sam"})

	for _, ctx := range []context.Context{kim, notSam} {
		if _, err := service.Update(ctx, "todo", []byte("<title>Chores</title>")); !errors.Is(err, core.ErrNotYours) {
			t.Errorf("Update() by someone else: error = %v, want ErrNotYours", err)
		}
		if _, err := service.Remove(ctx, "todo"); !errors.Is(err, core.ErrNotYours) {
			t.Errorf("Remove() by someone else: error = %v, want ErrNotYours", err)
		}
	}
	if got, want := core.ErrNotYours.Error(), "that app isn't yours; only its owner or the admin can change it"; got != want {
		t.Errorf("ErrNotYours = %q, want %q", got, want)
	}
	if app, err := service.App(onLaptop(t), "todo"); err != nil || app.Name != "Todo" || app.Owner != sam {
		t.Errorf("App(todo) = %+v, %v; want it unchanged, Sam's", app, err)
	}
}

func TestAnAppWithoutAnOwnerIsTheAdminsToChange(t *testing.T) {
	// Deployed on the laptop before the store joined: no owner yet.
	service, _ := newService(t)
	deploy(t, service, "<title>Todo</title>")

	if _, err := service.Update(onTailnet(t, sam), "todo", []byte("<title>Chores</title>")); !errors.Is(err, core.ErrNotYours) {
		t.Errorf("Update() by Sam: error = %v, want ErrNotYours", err)
	}
	if app, err := service.Update(onLaptop(t), "todo", []byte("<title>Chores</title>")); err != nil || app.Name != "Chores" {
		t.Errorf("Update() on the laptop = %+v, %v; want Chores", app, err)
	}
}

func TestChangesNeedACallerTheStoreCanTell(t *testing.T) {
	service := joinedWithSamsTodo(t)
	for name, ctx := range map[string]context.Context{
		"no caller":                        t.Context(),
		"a tailnet caller without a login": onTailnet(t, core.Person{Name: "Tagged"}),
	} {
		if _, err := service.Update(ctx, "todo", []byte("<title>Chores</title>")); !errors.Is(err, core.ErrUnidentified) {
			t.Errorf("Update() by %s: error = %v, want ErrUnidentified", name, err)
		}
		if _, err := service.Remove(ctx, "todo"); !errors.Is(err, core.ErrUnidentified) {
			t.Errorf("Remove() by %s: error = %v, want ErrUnidentified", name, err)
		}
	}
	if app, err := service.App(onLaptop(t), "todo"); err != nil || app.Name != "Todo" {
		t.Errorf("App(todo) = %+v, %v; want it unchanged", app, err)
	}
}

func TestAnUnknownSlugIsNotFoundForAnyone(t *testing.T) {
	service := joinedWithSamsTodo(t)
	kim := onTailnet(t, core.Person{Login: "kim@example.com", Name: "Kim"})

	if _, err := service.Update(kim, "nope", []byte("<title>Chores</title>")); !errors.Is(err, core.ErrNoAppToUpdate) {
		t.Errorf("Update(nope) by Kim: error = %v, want ErrNoAppToUpdate", err)
	}
	if _, err := service.Remove(kim, "nope"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove(nope) by Kim: error = %v, want ErrNotFound", err)
	}
}

func TestRemoveReportsAStoreFailure(t *testing.T) {
	service, store := newService(t)
	store.Close()

	_, err := service.Remove(onLaptop(t), "todo")

	if err == nil || errors.Is(err, core.ErrNotFound) {
		t.Errorf("Remove() on a closed store: error = %v, want the store's error", err)
	}
}

func TestMayChange(t *testing.T) {
	tests := []struct {
		name  string
		me    core.Me
		owner core.Person
		want  bool
	}{
		{"the owner", core.Me{Person: sam}, sam, true},
		{"someone else", core.Me{Person: sam}, gman, false},
		{"the admin", core.Me{Person: gman, Admin: true}, sam, true},
		{"the admin, an app without an owner", core.Me{Admin: true}, core.Person{}, true},
		{"no login, an app without an owner", core.Me{Person: core.Person{Name: "Tagged"}}, core.Person{}, false},
	}
	for _, tt := range tests {
		if got := tt.me.MayChange(tt.owner); got != tt.want {
			t.Errorf("%s: MayChange() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMayOpen(t *testing.T) {
	samsJustMe := core.App{Owner: sam, Sharing: core.JustMe}
	samsFamily := core.App{Owner: sam, Sharing: core.Family}
	tests := []struct {
		name string
		me   core.Me
		app  core.App
		want bool
	}{
		{"its owner, Just me", core.Me{Person: sam}, samsJustMe, true},
		{"someone else, Just me", core.Me{Person: kim}, samsJustMe, false},
		{"someone else, Family", core.Me{Person: kim}, samsFamily, true},
		{"the admin, Just me", core.Me{Person: gman, Admin: true}, samsJustMe, true},
		// The login decides, not the name.
		{"someone else with the owner's name", core.Me{Person: core.Person{Login: "other@example.com", Name: "Sam"}}, samsJustMe, false},
		{"no login, an app without an owner", core.Me{Person: core.Person{Name: "Tagged"}}, core.App{Sharing: core.JustMe}, false},
	}
	for _, tt := range tests {
		if got := tt.me.MayOpen(tt.app); got != tt.want {
			t.Errorf("%s: MayOpen() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// kim is someone else on the tailnet: neither an owner nor the admin.
var kim = core.Person{Login: "kim@example.com", Name: "Kim"}

func TestANewAppIsJustMe(t *testing.T) {
	service := joinedWithSamsTodo(t)

	app, err := service.App(onTailnet(t, sam), "todo")

	if err != nil || app.Sharing != core.JustMe {
		t.Errorf("App(todo) = %+v, %v; want it Just me", app, err)
	}
}

// slugs is the slugs of apps.
func slugs(apps []core.App) []string {
	var s []string
	for _, app := range apps {
		s = append(s, app.Slug)
	}
	return s
}

func TestAppsListsOnlyTheAppsTheCallerMayOpen(t *testing.T) {
	service := joinedWithSamsTodo(t)
	if _, err := service.Deploy(onTailnet(t, gman), []byte("<title>Chores</title>")); err != nil {
		t.Fatal(err)
	}
	listed := func(ctx context.Context) []string {
		t.Helper()
		apps, err := service.Apps(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slugs(apps)
	}

	// Both are Just me: each owner sees their own, the admin sees both
	// (on the tailnet and on the laptop), and Kim sees neither.
	for name, tt := range map[string]struct {
		ctx  context.Context
		want []string
	}{
		"Sam":                      {onTailnet(t, sam), []string{"todo"}},
		"Kim":                      {onTailnet(t, kim), nil},
		"the admin on the tailnet": {onTailnet(t, gman), []string{"todo", "chores"}},
		"the admin on the laptop":  {onLaptop(t), []string{"todo", "chores"}},
	} {
		if got := listed(tt.ctx); !slices.Equal(got, tt.want) {
			t.Errorf("Apps() for %s = %q, want %q", name, got, tt.want)
		}
	}

	// Shared with the family, Chores is listed for everyone.
	if _, err := service.Share(onTailnet(t, gman), "chores", core.Family); err != nil {
		t.Fatal(err)
	}
	if got := listed(onTailnet(t, kim)); !slices.Equal(got, []string{"chores"}) {
		t.Errorf("Apps() for Kim after sharing = %q, want chores", got)
	}
	if got := listed(onTailnet(t, sam)); !slices.Equal(got, []string{"todo", "chores"}) {
		t.Errorf("Apps() for Sam after sharing = %q, want todo and chores", got)
	}
}

func TestAppsNeedACallerTheStoreCanTell(t *testing.T) {
	service := joinedWithSamsTodo(t)

	if apps, err := service.Apps(t.Context()); !errors.Is(err, core.ErrUnidentified) {
		t.Errorf("Apps() with no caller = %+v, %v; want ErrUnidentified", apps, err)
	}
}

// failingList is a store whose List fails.
type failingList struct{ core.Store }

var errList = errors.New("can't list")

func (failingList) List(context.Context) ([]core.App, error) { return nil, errList }

func TestAppsReportsAStoreFailure(t *testing.T) {
	_, store := newService(t)
	service := core.NewService(failingList{store}, &fake.Clock{T: now}, &fake.IDs{}, fake.NewTailnet(fake.TailnetDomain))

	if _, err := service.Apps(onLaptop(t)); !errors.Is(err, errList) {
		t.Errorf("Apps() error = %v, want the store's", err)
	}
}

// opening opens every part of the app with the slug, on the port, as the
// caller in ctx: its stored app, by slug and by port, its page, manifest
// and icon, and returns the errors.
func opening(service *core.Service, ctx context.Context, slug string, port int) []error {
	_, app := service.App(ctx, slug)
	_, on := service.AppOn(ctx, port)
	_, page := service.Page(ctx, port)
	_, manifest := service.Manifest(ctx, port)
	_, icon := service.Icon(ctx, port, 192)
	return []error{app, on, page, manifest, icon}
}

func TestOnlyWhoMayOpenAnAppOpensIt(t *testing.T) {
	service := joinedWithSamsTodo(t)
	check := func(who string, ctx context.Context, want error) {
		t.Helper()
		for _, err := range opening(service, ctx, "todo", 8400) {
			if !errors.Is(err, want) {
				t.Errorf("opening todo as %s: error = %v, want %v", who, err, want)
			}
		}
	}

	check("Sam, its owner", onTailnet(t, sam), nil)
	check("the admin on the tailnet", onTailnet(t, gman), nil)
	check("the admin on the laptop", onLaptop(t), nil)
	check("Kim", onTailnet(t, kim), core.ErrNotShared)
	check("no one the store can tell", t.Context(), core.ErrUnidentified)

	// Shared with the family, Kim opens it; taken back, Kim can't.
	if _, err := service.Share(onTailnet(t, sam), "todo", core.Family); err != nil {
		t.Fatal(err)
	}
	check("Kim, once shared", onTailnet(t, kim), nil)
	if _, err := service.Share(onTailnet(t, sam), "todo", core.JustMe); err != nil {
		t.Fatal(err)
	}
	check("Kim, once taken back", onTailnet(t, kim), core.ErrNotShared)
	// An app that isn't there is not found, whoever asks.
	for _, err := range opening(service, onTailnet(t, kim), "nope", 8999) {
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("opening nope as Kim: error = %v, want ErrNotFound", err)
		}
	}
	if got, want := core.ErrNotShared.Error(), "that app is not shared with you"; got != want {
		t.Errorf("ErrNotShared = %q, want %q", got, want)
	}
}

func TestOnlyTheOwnerOrTheAdminSharesAnApp(t *testing.T) {
	for name, ctx := range samsTodoChangers {
		t.Run(name, func(t *testing.T) {
			service := joinedWithSamsTodo(t)

			app, err := service.Share(ctx(t), "todo", core.Family)

			// It stays Sam's, whoever shares it.
			if err != nil || app.Slug != "todo" || app.Sharing != core.Family || app.Owner != sam {
				t.Errorf("Share() = %+v, %v; want todo shared with the family, still Sam's", app, err)
			}
		})
	}
}

func TestShareRefusals(t *testing.T) {
	service := joinedWithSamsTodo(t)
	tests := []struct {
		name    string
		ctx     context.Context
		slug    string
		sharing core.Sharing
		want    error
	}{
		{"someone else", onTailnet(t, kim), "todo", core.Family, core.ErrNotYours},
		{"no one the store can tell", t.Context(), "todo", core.Family, core.ErrUnidentified},
		{"an unknown slug", onTailnet(t, sam), "nope", core.Family, core.ErrNotFound},
		{"an unknown sharing", onTailnet(t, sam), "todo", core.Sharing("everyone"), core.ErrNoSuchSharing},
	}
	for _, tt := range tests {
		if _, err := service.Share(tt.ctx, tt.slug, tt.sharing); !errors.Is(err, tt.want) {
			t.Errorf("Share() by %s: error = %v, want %v", tt.name, err, tt.want)
		}
	}
	// Nothing changed: Kim still can't open it.
	if _, err := service.App(onTailnet(t, kim), "todo"); !errors.Is(err, core.ErrNotShared) {
		t.Errorf("App(todo) as Kim = %v, want ErrNotShared: still Just me", err)
	}
}

// newServiceOn returns a Service over an empty in-memory store, on the
// tailnet.
func newServiceOn(t *testing.T, tailnet core.Tailnet) *core.Service {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: now}, &fake.IDs{}, tailnet)
}

// Each app gets a port of its own, which the node opens; removing it closes
// the port, which no later app gets, even one with its slug.
func TestEachAppIsServedOnAPortOfItsOwn(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service := newServiceOn(t, tailnet)

	todo, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))
	if err != nil || todo.Port != 8400 {
		t.Fatalf("Deploy(Todo) = %+v, %v; want port 8400", todo, err)
	}
	notes, err := service.Deploy(onLaptop(t), []byte("<title>Notes</title>"))
	if err != nil || notes.Port != 8401 {
		t.Fatalf("Deploy(Notes) = %+v, %v; want port 8401", notes, err)
	}
	if !tailnet.Serves(8400) || !tailnet.Serves(8401) {
		t.Error("the node doesn't serve ports 8400 and 8401, want both")
	}
	if got, err := service.AppOn(onLaptop(t), 8401); err != nil || got.Slug != "notes" {
		t.Errorf("AppOn(8401) = %+v, %v; want notes", got, err)
	}

	if _, err := service.Remove(onLaptop(t), "todo"); err != nil {
		t.Fatal(err)
	}
	if tailnet.Serves(8400) || !tailnet.Serves(8401) {
		t.Error("after removing todo: want port 8400 closed and 8401 still open")
	}
	again, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))
	if err != nil || again.Slug != "todo" || again.Port != 8402 {
		t.Errorf("Deploy(Todo) again = %+v, %v; want todo on port 8402", again, err)
	}
	// The old port finds nothing, though the slug is back.
	if _, err := service.AppOn(onLaptop(t), 8400); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("AppOn(8400) error = %v, want ErrNotFound", err)
	}
	if tailnet.Serves(8400) {
		t.Error("port 8400 is served again, want it closed for good")
	}
}

// fullStore is a store that has given every port.
type fullStore struct{ core.Store }

func (fullStore) Add(context.Context, core.App, core.PortRange) (core.App, error) {
	return core.App{}, core.ErrNoPortsLeft
}

func TestDeployIsRefusedOnceEveryPortIsGiven(t *testing.T) {
	_, store := newService(t)
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service := core.NewService(fullStore{store}, &fake.Clock{T: now}, &fake.IDs{}, tailnet)

	_, err := service.Deploy(onLaptop(t), []byte("<title>Todo</title>"))

	if !errors.Is(err, core.ErrNoPortsLeft) {
		t.Errorf("Deploy() error = %v, want ErrNoPortsLeft", err)
	}
	want := "the store has given out every app address it has (ports 8400 to 8999), " +
		"and an app's address is never given out twice, so it can't add a new app; you can still update an app it has"
	if got := core.ErrNoPortsLeft.Error(); got != want {
		t.Errorf("ErrNoPortsLeft = %q, want %q", got, want)
	}
	if tailnet.Serves(8400) {
		t.Error("the node serves port 8400, want nothing opened")
	}
}
