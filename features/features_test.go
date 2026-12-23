// Package features runs the business scenarios in *.feature with godog,
// in-process under go test, so they count toward coverage. The steps call
// the store's real HTTP handler (GraphQL included) over in-memory SQLite,
// with the fake clock and IDs. The feature files stay in the store's own
// language; the API details live here. Scenarios tagged @pending are skipped.
//
// Each request comes in the way a real one does: on the loopback listener,
// through web.Loopback as humhive serve wires it, or on the tailnet, through
// the fake tailnet's WhoIs (fake.Tailnet.Identify) from the address of the
// device the caller is signed in on. Until a step signs someone in, requests
// come in on the loopback listener, so the caller is whoever is on the
// store's laptop: the admin. That default lives only here.
//
// Which handler answers is decided by the address's port, as the listener
// decides on the real node (ADR 0028): the store's on the default port, and
// on an app's port that app's handler (web.NewAppHandler), but only while
// the fake tailnet serves the port; otherwise nothing is listening there.
// An address naming localhost or 127.0.0.1 is the loopback listener's, the
// store's, and reached only on the store's laptop. Any other address is on
// the tailnet: apps are never on the loopback listener, so on the store's
// laptop an address by the store's tailnet name is opened over the tailnet,
// from the laptop's own address, where its Tailscale is signed in as
// whoever joined the store: Gman, the admin, until a step says otherwise.
package features

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/web"
)

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		Name:                "humhive",
		ScenarioInitializer: initializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"."},
			Strict:   true,
			TestingT: t,
			// Scenarios tagged @pending are specified but not built yet; a
			// plan slice removes the tag when it builds them.
			Tags: "~@pending",
		},
	}
	require.Zero(t, suite.Run(), "the feature scenarios failed")
}

// app is an app as the API lists it.
type app struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Link  string `json:"link"`
	Owner *struct {
		Name string `json:"name"`
	} `json:"owner"`
	Sharing string `json:"sharing"`
}

// sharings are the API's names for who an app is shared with, by the
// scenarios' names.
var sharings = map[string]string{"Just me": "JUST_ME", "Family": "FAMILY"}

// store is one scenario's Humhive: a fresh in-memory store behind the real
// handler, on a fake tailnet it has joined as humhive.tail-test.ts.net
// (fake.TailnetDomain) unless a step says otherwise.
type store struct {
	db      *sqlite.Store
	service *core.Service
	handler http.Handler
	tailnet *fake.Tailnet
	// me is who the store said I am when I last opened it, and err what
	// the last step that tried something was told.
	me  me
	err error
	// opened is the page I last opened an app at, and listed the apps I
	// last looked at.
	opened *httptest.ResponseRecorder
	listed []app
	// signedIn is who I'm signed in to Tailscale as, and from the address
	// of the device I'm on; from is "" on the store's laptop (the loopback
	// listener).
	signedIn core.Person
	from     string
	// devices is how many devices people have signed in on.
	devices int
	// host is the Host my requests name, when a step says which.
	host string
	// tmp holds databases written by steps, removed after the scenario.
	tmp string
	// nameless are the people who have no display name in Tailscale, only
	// a login.
	nameless map[string]bool
	// letIn is how letting someone in was going when I last started it or
	// looked at the store page.
	letIn letSomeoneIn
}

// me is who the API says I am.
type me struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

// The tailnet addresses the scenarios' devices have.
const (
	// laptopAddress is the store's laptop's own address on the tailnet: its
	// Tailscale app's, signed in as whoever uses the laptop. It isn't the
	// store's node, and a request from it comes in on the tailnet listener.
	laptopAddress = "100.64.0.1"
	// unknownAddress is a device WhoIs can't tell anything about.
	unknownAddress = "100.64.0.99"
	// taggedAddress is a tagged device, which belongs to no login.
	taggedAddress = "100.64.0.98"
)

// person is the Tailscale login of someone a scenario names: "Sam" is
// sam@example.com, shown as Sam, unless a step said they have no display
// name in Tailscale.
func (s *store) person(name string) core.Person {
	p := core.Person{Login: strings.ToLower(name) + "@example.com", Name: name}
	if s.nameless[name] {
		p.Name = ""
	}
	return p
}

func initializeScenario(sc *godog.ScenarioContext) {
	s := &store{}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*s = store{}
		db, err := sqlite.Memory(ctx)
		if err != nil {
			return ctx, err
		}
		s.db = db
		s.tailnet = fake.NewTailnet("")
		admin := s.person("Gman")
		s.tailnet.JoinAs(fake.TailnetDomain, admin)
		s.tailnet.AddPeer(laptopAddress, admin)
		return ctx, s.start(ctx)
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if s.tmp != "" {
			os.RemoveAll(s.tmp)
		}
		return ctx, s.db.Close()
	})

	sc.Given(`^the store hasn't joined my tailnet yet$`, func() { s.tailnet.Join("") })
	sc.Given(`^Tailscale asks me to log in at "([^"]*)"$`, func(link string) { s.tailnet.ShowLoginLink(link) })
	sc.When(`^the store joins my tailnet as "([^"]*)"$`, s.joinTailnet)
	sc.Given(`^the store was joined to the tailnet by "([^"]*)"$`, s.joinedBy)
	sc.Given(`^I am signed in as "([^"]*)"$`, s.signIn)
	sc.Given(`^"([^"]*)" has no display name in Tailscale$`, func(name string) {
		if s.nameless == nil {
			s.nameless = map[string]bool{}
		}
		s.nameless[name] = true
	})
	sc.Given(`^I am on the tailnet from a device Tailscale can't place$`, func() { s.from = unknownAddress })
	sc.Given(`^I am on the tailnet from a tagged device with no login$`, func() {
		// In the fake a tagged device is a peer with an empty core.Person,
		// which the fake treats like an unknown address, so this example
		// proves the store's behaviour, not that the real adapter rejects
		// tagged nodes. That is proved in internal/tailnet's WhoIs tests
		// against the test control server (e.g. TestCallersAreWhoWhoIsSays).
		s.from = taggedAddress
		s.tailnet.AddPeer(s.from, core.Person{})
	})
	sc.Given(`^the store has been tagged and restarted$`, s.taggedAndRestarted)
	sc.Given(`^an app titled "([^"]*)" was added before apps had owners$`, s.addedBeforeOwners)
	sc.When(`^the store starts$`, s.starts)
	sc.When(`^I open the store$`, s.openStore)
	sc.When(`^I open the store on its own laptop$`, func() {
		s.from = ""
		s.openStore()
	})
	sc.When(`^I open the store over the tailnet, naming the store's laptop as its address$`, func() {
		s.host = "localhost"
		s.openStore()
	})
	sc.When(`^I open the store over the tailnet, coming from the laptop's own network address$`, func() {
		s.tailnet.AddPeer(laptopAddress, s.signedIn)
		s.from = laptopAddress
		s.openStore()
	})
	sc.Then(`^the store shows I'm signed in as "([^"]*)"$`, s.showsSignedInAs)
	sc.Then(`^I am the admin$`, func() error { return s.isAdmin(true) })
	sc.Then(`^I am not the admin$`, func() error { return s.isAdmin(false) })
	sc.Then(`^"([^"]*)" belongs to "([^"]*)"$`, s.belongsTo)
	sc.When(`^I add an app titled "([^"]*)"$`, s.addApp)
	sc.Given(`^I have added an app titled "([^"]*)"$`, s.addApp)
	sc.When(`^I deploy an app titled "([^"]*)" with the slug "([^"]*)"$`, s.updateApp)
	sc.When(`^I try to deploy an app titled "([^"]*)" with the slug "([^"]*)"$`, s.tryToUpdateApp)
	sc.When(`^I remove the app with the slug "([^"]*)"$`, s.removeApp)
	sc.Given(`^I have removed the app with the slug "([^"]*)"$`, s.removeApp)
	sc.When(`^I try to add an app titled "([^"]*)"$`, func(title string) { s.err = s.addApp(title) })
	sc.Given(`^every app address has been given to an app that's since been removed$`, s.useUpAddresses)
	sc.Then(`^"([^"]*)" has an address apart from the store's and from "([^"]*)"'s$`, s.hasAddressApart)
	sc.Then(`^opening "([^"]*)" at its own address shows "([^"]*)"$`, s.opensAtItsAddress)
	sc.Then(`^I'm sent on to "([^"]*)" at its own address$`, s.sentOn)
	sc.When(`^I try to manage the store from "([^"]*)"'s own address$`, s.tryToManageFrom)
	sc.Then(`^the store isn't found there$`, s.notFound)
	sc.When(`^I try to remove the app with the slug "([^"]*)"$`, s.tryToRemoveApp)
	sc.Given(`^"([^"]*)" has added an app titled "([^"]*)"$`, s.addedBy)
	sc.Then(`^"([^"]*)" is unchanged$`, s.isUnchanged)
	sc.Then(`^I'm told "([^"]*)"$`, s.told)
	sc.Then(`^"([^"]*)" isn't listed in my apps$`, s.isNotListed)
	sc.Then(`^opening "([^"]*)" finds nothing$`, s.findsNothing)
	sc.Then(`^"([^"]*)" has no address yet$`, s.hasNoAddress)
	sc.Then(`^"([^"]*)" is listed in my apps$`, s.isListed)
	sc.Then(`^"([^"]*)" has the address "([^"]*)"$`, s.hasAddress)
	sc.Then(`^opening "([^"]*)" shows "([^"]*)"$`, s.opens)
	sc.Then(`^"([^"]*)" can be added to the Home Screen as "([^"]*)"$`, s.addsToHomeScreen)
	sc.Then(`^"([^"]*)" has a (\d+) and a (\d+) pixel icon$`, s.hasIcons)
	sc.When(`^I open "([^"]*)"$`, s.openAppOrAddress)
	sc.When(`^I open "([^"]*)" on the store's laptop$`, func(address string) error {
		return s.onLaptop(func() error { return s.openAddress(address) })
	})
	sc.Then(`^I'm not sent on to "([^"]*)"$`, s.notSentOn)
	sc.Then(`^nothing is found there$`, s.notFound)
	sc.Then(`^I see "([^"]*)"$`, s.see)
	sc.Then(`^I can open "([^"]*)"$`, s.canOpen)
	sc.Then(`^"([^"]*)" can open "([^"]*)"$`, func(name, title string) error {
		return s.as(name, func() error { return s.canOpen(title) })
	})
	sc.When(`^I share "([^"]*)" with "([^"]*)"$`, s.share)
	sc.When(`^I try to share "([^"]*)" with "([^"]*)"$`, func(title, with string) { s.err = s.share(title, with) })
	sc.Given(`^"([^"]*)" has shared "([^"]*)" with "([^"]*)"$`, func(name, title, with string) error {
		return s.as(name, func() error { return s.share(title, with) })
	})
	sc.Then(`^"([^"]*)" is shared with "([^"]*)"$`, s.isSharedWith)
	sc.Then(`^"([^"]*)" is listed in "([^"]*)"'s apps$`, func(title, name string) error {
		return s.as(name, func() error { return s.isListed(title) })
	})
	sc.When(`^I look at my apps$`, func() { s.listed, s.err = s.apps() })
	sc.Then(`^"([^"]*)" is listed in my apps as "([^"]*)"$`, s.isListedAs)
	sc.Then(`^the store asks me to log in at "([^"]*)"$`, s.asksToLogIn)
	sc.Then(`^the store no longer asks me to log in$`, func() error { return s.asksToLogIn("") })
	s.lettingSomeoneInSteps(sc)
}

// start starts the store over s.db: a new service and handler, as humhive
// serve makes them. Once the store has joined, its node reports who it
// joined as, as the real one does each time it comes up.
func (s *store) start(ctx context.Context) error {
	clock := &fake.Clock{T: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
	s.service = core.NewService(s.db, clock, &fake.IDs{}, s.tailnet)
	s.handler = web.NewHandler(s.service)
	if s.tailnet.Domain() == "" {
		return nil
	}
	return s.service.Joined(ctx, s.tailnet.Owner())
}

// joinedBy makes the store's node join the tailnet as name's login, and
// report it.
func (s *store) joinedBy(ctx context.Context, name string) error {
	s.tailnet.JoinAs(fake.TailnetDomain, s.person(name))
	return s.service.Joined(ctx, s.tailnet.Owner())
}

// signIn signs me in to Tailscale as name, on a device of my own on the
// tailnet, which my requests then come from.
func (s *store) signIn(name string) {
	s.signedIn = s.person(name)
	// Each device its own address: 100.64.0.10 and up.
	s.from = fmt.Sprintf("100.64.0.%d", 10+s.devices)
	s.devices++
	s.tailnet.AddPeer(s.from, s.signedIn)
}

// taggedAndRestarted tags the store's node, so it belongs to no login, and
// starts the store again on the same database.
func (s *store) taggedAndRestarted(ctx context.Context) error {
	s.tailnet.Tag()
	return s.start(ctx)
}

// addedBeforeOwners writes a database file as a humhive from before apps had
// owners left it (testdata/before-owners.sql), with one app titled title,
// for the store to start on.
func (s *store) addedBeforeOwners(ctx context.Context, title string) error {
	dir, err := os.MkdirTemp("", "humhive-features-")
	if err != nil {
		return err
	}
	s.tmp = dir
	schema, err := os.ReadFile("../testdata/before-owners.sql")
	if err != nil {
		return err
	}
	old, err := sql.Open("sqlite", filepath.Join(dir, "humhive.db"))
	if err != nil {
		return err
	}
	defer old.Close()
	if _, err := old.ExecContext(ctx, string(schema)); err != nil {
		return err
	}
	_, err = old.ExecContext(ctx, `INSERT INTO apps (id, slug, name, html, created_at) VALUES ('old-1', ?, ?, ?, 0)`,
		slugOf(title), title, page(title))
	return err
}

// slugOf is the slug the store gives a title made of words.
func slugOf(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), "-"))
}

// starts starts the store on the database a step wrote, which it upgrades.
func (s *store) starts(ctx context.Context) error {
	db, err := sqlite.Open(ctx, filepath.Join(s.tmp, "humhive.db"))
	if err != nil {
		return err
	}
	s.db.Close()
	s.db = db
	return s.start(ctx)
}

// openStore opens the store page, which asks the API who I am.
func (s *store) openStore() {
	var data struct {
		Me me `json:"me"`
	}
	s.err = s.graphql(strings.NewReader(`{"query":"{ me { login name admin } }"}`), "application/json", &data)
	s.me = data.Me
}

func (s *store) showsSignedInAs(name string) error {
	if s.err != nil || s.me.Name != name {
		return fmt.Errorf("the store shows me as %+v (%v), want %q", s.me, s.err, name)
	}
	return nil
}

// isAdmin checks whether the store said I'm the admin. A caller the store
// couldn't tell got no answer, so isn't the admin.
func (s *store) isAdmin(want bool) error {
	if s.err != nil && !want {
		return nil
	}
	if s.err != nil || s.me.Admin != want {
		return fmt.Errorf("the store says I am %+v (%v), want admin %v", s.me, s.err, want)
	}
	return nil
}

func (s *store) belongsTo(title, name string) error {
	a, err := s.find(title)
	if err != nil {
		return err
	}
	if a.Owner == nil || a.Owner.Name != name {
		return fmt.Errorf("%q belongs to %+v, want %q", title, a.Owner, name)
	}
	return nil
}

// addApp deploys a one-file app with the title, as the MCP server will: a
// GraphQL multipart upload.
func (s *store) addApp(title string) error {
	return s.deploy(title, nil)
}

// updateApp deploys a one-file app with the title as the app with the slug.
func (s *store) updateApp(title, slug string) error {
	return s.deploy(title, &slug)
}

// tryToUpdateApp is updateApp, keeping what the store said for told.
func (s *store) tryToUpdateApp(title, slug string) {
	s.err = s.deploy(title, &slug)
}

// tryToRemoveApp is removeApp, keeping what the store said for told.
func (s *store) tryToRemoveApp(slug string) {
	s.err = s.removeApp(slug)
}

// addedBy adds an app titled title as name.
func (s *store) addedBy(name, title string) error {
	return s.as(name, func() error { return s.addApp(title) })
}

// as does step as name, signed in on a device of their own, then goes back
// to whoever I was.
func (s *store) as(name string, step func() error) error {
	signedIn, from := s.signedIn, s.from
	defer func() { s.signedIn, s.from = signedIn, from }()
	s.signIn(name)
	return step()
}

// openApp opens the app titled title at its address, as a browser does,
// whether or not I can see it in my apps. A refusal is what I'm told.
func (s *store) openApp(title string) error {
	link, err := s.linkOf(title)
	if err != nil {
		return err
	}
	return s.openAddress(link)
}

// openAppOrAddress opens what the step names: an address (an old link,
// say), or else the app titled that.
func (s *store) openAppOrAddress(what string) error {
	if strings.Contains(what, "://") {
		return s.openAddress(what)
	}
	return s.openApp(what)
}

// openAddress opens the address, as a browser does, without following a
// redirect. Anything but the page is what I'm told.
func (s *store) openAddress(address string) error {
	w, err := s.open(address)
	if err != nil {
		return err
	}
	s.opened, s.err = w, nil
	if w.Code != http.StatusOK {
		s.err = pageError{code: w.Code, text: w.Body.String()}
	}
	return nil
}

// linkOf is the address of the app titled title, looked up from the store's
// own laptop, as the admin, who sees every app.
func (s *store) linkOf(title string) (string, error) {
	var link string
	err := s.onLaptop(func() error {
		a, err := s.find(title)
		link = a.Link
		return err
	})
	return link, err
}

// sentOn checks that the address I last opened sent me on to the app titled
// title at its own address, and that the app is there.
func (s *store) sentOn(title string) error {
	link, err := s.linkOf(title)
	if err != nil {
		return err
	}
	if s.opened == nil || s.opened.Code != http.StatusFound || s.opened.Header().Get("Location") != link {
		return fmt.Errorf("I was answered %v, want sent on to %s", s.opened, link)
	}
	return s.opens(link, title)
}

// notSentOn checks that the address I last opened didn't send me on to the
// app titled title, nor anywhere else.
func (s *store) notSentOn(title string) error {
	if s.opened == nil || s.opened.Code == http.StatusFound || s.opened.Header().Get("Location") != "" {
		return fmt.Errorf("I was answered %v, want not sent on to %q", s.opened, title)
	}
	return nil
}

// hasAddressApart checks that the app titled title has an address of its
// own: another origin than the store's and the other app's.
func (s *store) hasAddressApart(title, other string) error {
	link, err := s.linkOf(title)
	if err != nil {
		return err
	}
	otherLink, err := s.linkOf(other)
	if err != nil {
		return err
	}
	origin := func(address string) string {
		u, _ := url.Parse(address)
		port := u.Port()
		if port == "" {
			port = "443"
		}
		return u.Scheme + "://" + u.Hostname() + ":" + port
	}
	store := "https://" + s.tailnet.Domain() + "/"
	if link == "" || origin(link) == origin(store) || origin(link) == origin(otherLink) {
		return fmt.Errorf("%q is at %q, the store at %q and %q at %q; want an origin of its own", title, link, store, other, otherLink)
	}
	return nil
}

// opensAtItsAddress opens the app titled title at its own address.
func (s *store) opensAtItsAddress(title, shows string) error {
	link, err := s.linkOf(title)
	if err != nil {
		return err
	}
	return s.opens(link, shows)
}

// tryToManageFrom asks the API at the app titled title's own address what
// apps the store has, as a page there might, keeping the answer.
func (s *store) tryToManageFrom(title string) error {
	link, err := s.linkOf(title)
	if err != nil {
		return err
	}
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	h, err := s.listener(u)
	if err != nil {
		return err
	}
	r := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"{ apps { slug } }"}`))
	r.Host = u.Host
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set(web.Header, "1")
	s.opened = s.send(r, h, true)
	return nil
}

// notFound checks that what I last opened or tried found nothing there.
func (s *store) notFound() error {
	if s.opened == nil || s.opened.Code != http.StatusNotFound {
		return fmt.Errorf("I was answered %v, want 404 Not Found", s.opened)
	}
	return nil
}

// useUpAddresses adds apps until every app address has been given out,
// removing each before the next, so the store never holds more than one.
func (s *store) useUpAddresses() error {
	for range core.AppPorts.Last - core.AppPorts.First + 1 {
		if err := s.addApp("Stopgap"); err != nil {
			return err
		}
		if err := s.removeApp("stopgap"); err != nil {
			return err
		}
	}
	return nil
}

// see checks that the app I last opened is the one titled title.
func (s *store) see(title string) error {
	if s.opened == nil || s.opened.Code != http.StatusOK || !strings.Contains(s.opened.Body.String(), "<title>"+title+"</title>") {
		return fmt.Errorf("I opened %v (%v), want the app titled %q", s.opened, s.err, title)
	}
	return nil
}

// canOpen opens the app titled title and checks it's the one.
func (s *store) canOpen(title string) error {
	if err := s.openApp(title); err != nil {
		return err
	}
	return s.see(title)
}

// share shares the app titled title with the scenario's name for who: "Just
// me" or "Family".
func (s *store) share(title, with string) error {
	sharing, ok := sharings[with]
	if !ok {
		return fmt.Errorf("an app is shared with %q: want one of %v", with, sharings)
	}
	request, _ := json.Marshal(map[string]any{
		"query":     "mutation($slug: String!, $with: Sharing!) { shareApp(slug: $slug, with: $with) { slug sharing } }",
		"variables": map[string]any{"slug": slugOf(title), "with": sharing},
	})
	var data struct {
		ShareApp app `json:"shareApp"`
	}
	return s.graphql(bytes.NewReader(request), "application/json", &data)
}

// isSharedWith checks who the app titled title is shared with. It looks
// from the store's own laptop, as the admin, who sees every app.
func (s *store) isSharedWith(title, with string) error {
	return s.onLaptop(func() error {
		a, err := s.find(title)
		if err != nil {
			return err
		}
		if a.Sharing != sharings[with] {
			return fmt.Errorf("%q is shared with %q, want %q (%s)", title, a.Sharing, with, sharings[with])
		}
		return nil
	})
}

// isListedAs checks the apps I last looked at list the one titled title as
// shown: its name, then who owns it.
func (s *store) isListedAs(title, shown string) error {
	if s.err != nil {
		return s.err
	}
	for _, a := range s.listed {
		if a.Name != title {
			continue
		}
		if a.Owner == nil || a.Name+", by "+a.Owner.Name != shown {
			return fmt.Errorf("%q is listed as %+v, want %q", title, a, shown)
		}
		return nil
	}
	return fmt.Errorf("%q isn't listed; the apps are %+v", title, s.listed)
}

// isUnchanged checks that the app titled title is still listed under that
// name and still opens as the page it was added with. It looks from the
// store's own laptop, so it can check after a caller the store can't tell.
func (s *store) isUnchanged(title string) error {
	return s.onLaptop(func() error {
		a, err := s.find(title)
		if err != nil {
			return err
		}
		if a.Slug != slugOf(title) {
			return fmt.Errorf("%q has the slug %q, want %q", title, a.Slug, slugOf(title))
		}
		return s.opens(a.Link, title)
	})
}

// onLaptop does step from the store's own laptop, as the admin, who sees
// every app, then goes back to wherever I was.
func (s *store) onLaptop(step func() error) error {
	from, host := s.from, s.host
	s.from, s.host = "", ""
	defer func() { s.from, s.host = from, host }()
	return step()
}

// beforeJoin is what an app's address says while the store hasn't joined
// the tailnet yet.
const beforeJoin = "this app opens at its own address on your tailnet, once the store has joined it. Log in to Tailscale from the store page here first."

// pageStatus is the status a page answer that says a message comes with:
// 503 Service Unavailable before the store has joined the tailnet, else 403
// Forbidden, a page the store refused.
var pageStatus = map[string]int{beforeJoin: http.StatusServiceUnavailable}

// told checks that the store answered the last try with the one error
// message: from the API, exactly that message; on a page it didn't show, an
// answer with the message's status (pageStatus) that says it.
func (s *store) told(message string) error {
	var answer apiErrors
	if errors.As(s.err, &answer) && len(answer) == 1 && answer[0] == message {
		return nil
	}
	want, ok := pageStatus[message]
	if !ok {
		want = http.StatusForbidden
	}
	var page pageError
	if errors.As(s.err, &page) && page.code == want && strings.Contains(page.text, message) {
		return nil
	}
	return fmt.Errorf("the store said %v, want %d %q", s.err, want, message)
}

// pageError is a page the store refused to show, with what it said.
type pageError struct {
	code int
	text string
}

func (e pageError) Error() string {
	return fmt.Sprintf("the store answered %d %q", e.code, e.text)
}

// page is a one-file app titled title.
func page(title string) []byte {
	return fmt.Appendf(nil, "<!doctype html><html><head><title>%s</title></head><body><h1>%s</h1></body></html>", title, title)
}

// deploy uploads a one-file app with the title, as a new app (slug nil) or
// as the app with the slug.
func (s *store) deploy(title string, slug *string) error {
	operations, _ := json.Marshal(map[string]any{
		"query":     "mutation($file: Upload!, $slug: String) { deployApp(file: $file, slug: $slug) { slug } }",
		"variables": map[string]any{"file": nil, "slug": slug},
	})
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("operations", string(operations))
	mw.WriteField("map", `{"0":["variables.file"]}`)
	part, _ := mw.CreateFormFile("0", "app.html")
	part.Write(page(title))
	mw.Close()
	var data struct {
		DeployApp app `json:"deployApp"`
	}
	return s.graphql(&body, mw.FormDataContentType(), &data)
}

func (s *store) removeApp(slug string) error {
	request, _ := json.Marshal(map[string]any{
		"query":     "mutation($slug: String!) { removeApp(slug: $slug) { slug } }",
		"variables": map[string]any{"slug": slug},
	})
	var data struct {
		RemoveApp app `json:"removeApp"`
	}
	return s.graphql(bytes.NewReader(request), "application/json", &data)
}

func (s *store) apps() ([]app, error) {
	var data struct {
		Apps []app `json:"apps"`
	}
	err := s.graphql(strings.NewReader(`{"query":"{ apps { slug name link owner { name } sharing } }"}`), "application/json", &data)
	return data.Apps, err
}

func (s *store) find(name string) (app, error) {
	apps, err := s.apps()
	if err != nil {
		return app{}, err
	}
	for _, a := range apps {
		if a.Name == name {
			return a, nil
		}
	}
	return app{}, fmt.Errorf("%q isn't listed; the apps are %+v", name, apps)
}

func (s *store) isListed(name string) error {
	_, err := s.find(name)
	return err
}

func (s *store) isNotListed(name string) error {
	apps, err := s.apps()
	if err != nil {
		return err
	}
	for _, a := range apps {
		if a.Name == name {
			return fmt.Errorf("%q is listed, want it gone; the apps are %+v", name, apps)
		}
	}
	return nil
}

// joinTailnet makes the store join the tailnet, as it does once the owner
// has logged in to Tailscale.
func (s *store) joinTailnet(domain string) { s.tailnet.Join(domain) }

// asksToLogIn checks the link the API gives to log in to Tailscale with
// (null decodes as ""), so "" checks the store asks for no login.
func (s *store) asksToLogIn(link string) error {
	var data struct {
		Tailnet struct {
			LoginLink string `json:"loginLink"`
		} `json:"tailnet"`
	}
	if err := s.graphql(strings.NewReader(`{"query":"{ tailnet { loginLink } }"}`), "application/json", &data); err != nil {
		return err
	}
	if got := data.Tailnet.LoginLink; got != link {
		return fmt.Errorf("the store asks me to log in at %q, want %q", got, link)
	}
	return nil
}

func (s *store) hasNoAddress(name string) error {
	a, err := s.find(name)
	if err != nil {
		return err
	}
	if a.Link != "" {
		return fmt.Errorf("%q's address is %q, want none yet", name, a.Link)
	}
	return nil
}

func (s *store) hasAddress(name, address string) error {
	a, err := s.find(name)
	if err != nil {
		return err
	}
	if a.Link != address {
		return fmt.Errorf("%q's address is %q, want %q", name, a.Link, address)
	}
	return nil
}

// errNothingListening is opening an address on a port nothing listens on.
var errNothingListening = errors.New("nothing is listening there")

// listener returns the handler of the tailnet node's listener at the
// address's port, as the node routes by listener: the store's on the
// default port (or 443), or the app's on its port while the tailnet serves
// it. Anything else is errNothingListening.
func (s *store) listener(u *url.URL) (http.Handler, error) {
	port := u.Port()
	if port == "" || port == "443" {
		return s.handler, nil
	}
	n, err := strconv.Atoi(port)
	if err != nil || !s.tailnet.Serves(n) {
		return nil, fmt.Errorf("opening %s: %w", u, errNothingListening)
	}
	return web.NewAppHandler(s.service, n), nil
}

// onLoopback reports whether the address names the store's laptop itself,
// which only the loopback listener answers.
func onLoopback(u *url.URL) bool {
	return u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
}

// open opens an address on the store, as a browser does: on the loopback
// listener when it names the store's laptop itself, else on the tailnet, at
// the listener its port names.
func (s *store) open(address string) (*httptest.ResponseRecorder, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	r := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	r.Host = u.Host
	if onLoopback(u) {
		w := httptest.NewRecorder()
		web.Loopback(s.handler).ServeHTTP(w, r)
		return w, nil
	}
	h, err := s.listener(u)
	if err != nil {
		return nil, err
	}
	return s.send(r, h, true), nil
}

func (s *store) opens(address, title string) error {
	w, err := s.open(address)
	if err != nil {
		return err
	}
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<title>"+title+"</title>") {
		return fmt.Errorf("opening %s gave %d %q, want the app titled %q", address, w.Code, w.Body, title)
	}
	return nil
}

// findsNothing checks that opening the address finds no page: nothing
// listens there, or it's not found.
func (s *store) findsNothing(address string) error {
	w, err := s.open(address)
	if errors.Is(err, errNothingListening) {
		return nil
	}
	if err != nil {
		return err
	}
	if w.Code != http.StatusNotFound {
		return fmt.Errorf("opening %s gave %d %q, want 404 Not Found", address, w.Code, w.Body)
	}
	return nil
}

// manifest is the part of a web manifest the scenarios check.
type manifest struct {
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	StartURL  string `json:"start_url"`
	Display   string `json:"display"`
	Icons     []struct {
		Src   string `json:"src"`
		Sizes string `json:"sizes"`
		Type  string `json:"type"`
	} `json:"icons"`
}

// get fetches an address from the store, failing unless it's 200 with that
// Content-Type.
func (s *store) get(address *url.URL, contentType string) ([]byte, error) {
	w, err := s.open(address.String())
	if err != nil {
		return nil, err
	}
	if got := w.Header().Get("Content-Type"); w.Code != http.StatusOK || got != contentType {
		return nil, fmt.Errorf("GET %s gave %d %s, want 200 %s", address, w.Code, got, contentType)
	}
	return w.Body.Bytes(), nil
}

// manifest follows the app page's manifest link, as a phone's browser does,
// and checks the page links an apple-touch-icon too.
func (s *store) manifest(name string) (manifest, *url.URL, error) {
	a, err := s.find(name)
	if err != nil {
		return manifest{}, nil, err
	}
	page, err := url.Parse(a.Link)
	if err != nil {
		return manifest{}, nil, err
	}
	doc, err := s.get(page, "text/html; charset=utf-8")
	if err != nil {
		return manifest{}, nil, err
	}
	links := headLinks(doc)
	if links["apple-touch-icon"] == "" || links["manifest"] == "" {
		return manifest{}, nil, fmt.Errorf("%s links %v, want a manifest and an apple-touch-icon", page, links)
	}
	address := page.ResolveReference(&url.URL{Path: links["manifest"]})
	body, err := s.get(address, "application/manifest+json")
	if err != nil {
		return manifest{}, nil, err
	}
	var m manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return manifest{}, nil, fmt.Errorf("%s isn't JSON: %w", address, err)
	}
	return m, address, nil
}

// headLinks returns the href of each <link> in doc, by rel.
func headLinks(doc []byte) map[string]string {
	links := map[string]string{}
	z := html.NewTokenizer(bytes.NewReader(doc))
	for tt := z.Next(); tt != html.ErrorToken; tt = z.Next() {
		t := z.Token()
		if t.Data != "link" {
			continue
		}
		var rel, href string
		for _, a := range t.Attr {
			switch a.Key {
			case "rel":
				rel = a.Val
			case "href":
				href = a.Val
			}
		}
		links[rel] = href
	}
	return links
}

func (s *store) addsToHomeScreen(name, label string) error {
	m, address, err := s.manifest(name)
	if err != nil {
		return err
	}
	a, err := s.find(name)
	if err != nil {
		return err
	}
	if m.Name != name || m.ShortName != label || m.Display != "standalone" ||
		address.ResolveReference(&url.URL{Path: m.StartURL}).String() != a.Link {
		return fmt.Errorf("%s = %+v, want %q labelled %q, opening %s on its own", address, m, name, label, a.Link)
	}
	return nil
}

func (s *store) hasIcons(name string, small, large int) error {
	m, address, err := s.manifest(name)
	if err != nil {
		return err
	}
	var sizes []int
	for _, icon := range m.Icons {
		body, err := s.get(address.ResolveReference(&url.URL{Path: icon.Src}), icon.Type)
		if err != nil {
			return err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("%s isn't a PNG: %w", icon.Src, err)
		}
		if want := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); icon.Sizes != want {
			return fmt.Errorf("%s is %s, but the manifest says %s", icon.Src, want, icon.Sizes)
		}
		sizes = append(sizes, cfg.Width)
	}
	if !slices.Equal(sizes, []int{small, large}) {
		return fmt.Errorf("%q's icons are %v pixels, want %d and %d", name, sizes, small, large)
	}
	return nil
}

// send sends r to h, a listener's handler, the way I reach it: on the
// tailnet from my device's address, where the fake tailnet's WhoIs says who
// I am; or, when I'm on the store's laptop, on the loopback listener
// (web.Loopback, as humhive serve wires it), but for a listener only on the
// tailnet (tailnetOnly set), which the laptop reaches from its own tailnet
// address.
func (s *store) send(r *http.Request, h http.Handler, tailnetOnly bool) *httptest.ResponseRecorder {
	from := s.from
	if from == "" && tailnetOnly {
		from = laptopAddress
	}
	if from != "" {
		r.RemoteAddr = from + ":41234"
		h = s.tailnet.Identify(h)
	} else {
		h = web.Loopback(h)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// graphql posts a request to the API and decodes its data into out.
func (s *store) graphql(body io.Reader, contentType string, out any) error {
	r := httptest.NewRequest(http.MethodPost, "/graphql", body)
	// The store's own name: localhost on the laptop, its tailnet name on
	// the tailnet, unless a step names another.
	r.Host = "localhost:4747"
	if s.from != "" {
		r.Host = s.tailnet.Domain()
	}
	if s.host != "" {
		r.Host = s.host
	}
	r.Header.Set("Content-Type", contentType)
	r.Header.Set(web.Header, "1")
	w := s.send(r, s.handler, false)
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		return fmt.Errorf("the API answered %d %q: %w", w.Code, w.Body, err)
	}
	if len(resp.Errors) > 0 {
		answer := make(apiErrors, len(resp.Errors))
		for i, e := range resp.Errors {
			answer[i] = e.Message
		}
		return answer
	}
	return json.Unmarshal(resp.Data, out)
}

// apiErrors are the messages of an API answer with errors.
type apiErrors []string

func (e apiErrors) Error() string {
	return fmt.Sprintf("the API answered with errors: %q", []string(e))
}
