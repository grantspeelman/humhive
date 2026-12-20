// Package features runs the business scenarios in *.feature with godog,
// in-process under go test, so they count toward coverage. The steps call
// the store's real HTTP handler (GraphQL included) over in-memory SQLite,
// with the fake clock and IDs. The feature files stay in the store's own
// language; the API details live here. Scenarios tagged @pending are skipped.
package features

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
	Slug string `json:"slug"`
	Name string `json:"name"`
	Link string `json:"link"`
}

// store is one scenario's Humhive: a fresh in-memory store behind the real
// handler, on a fake tailnet it has joined as humhive.tail-test.ts.net
// (fake.TailnetDomain) unless a step says otherwise.
type store struct {
	handler http.Handler
	tailnet *fake.Tailnet
	close   func() error
	// err is what the last step that tried something was told.
	err error
}

func initializeScenario(sc *godog.ScenarioContext) {
	s := &store{}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		db, err := sqlite.Memory(ctx)
		if err != nil {
			return ctx, err
		}
		clock := &fake.Clock{T: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
		s.tailnet = fake.NewTailnet(fake.TailnetDomain)
		s.handler = web.NewHandler(core.NewService(db, clock, &fake.IDs{}, s.tailnet))
		s.close = db.Close
		return ctx, nil
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		return ctx, s.close()
	})

	sc.Given(`^the store hasn't joined my tailnet yet$`, func() { s.tailnet.Join("") })
	sc.Given(`^Tailscale asks me to log in at "([^"]*)"$`, func(link string) { s.tailnet.ShowLoginLink(link) })
	sc.When(`^the store joins my tailnet as "([^"]*)"$`, s.joinTailnet)
	sc.When(`^I add an app titled "([^"]*)"$`, s.addApp)
	sc.Given(`^I have added an app titled "([^"]*)"$`, s.addApp)
	sc.When(`^I deploy an app titled "([^"]*)" with the slug "([^"]*)"$`, s.updateApp)
	sc.When(`^I try to deploy an app titled "([^"]*)" with the slug "([^"]*)"$`, s.tryToUpdateApp)
	sc.When(`^I remove the app with the slug "([^"]*)"$`, s.removeApp)
	sc.Then(`^I'm told "([^"]*)"$`, s.told)
	sc.Then(`^"([^"]*)" isn't listed in my apps$`, s.isNotListed)
	sc.Then(`^opening "([^"]*)" finds nothing$`, s.findsNothing)
	sc.Then(`^"([^"]*)" has no address yet$`, s.hasNoAddress)
	sc.Then(`^"([^"]*)" is listed in my apps$`, s.isListed)
	sc.Then(`^"([^"]*)" has the address "([^"]*)"$`, s.hasAddress)
	sc.Then(`^opening "([^"]*)" shows "([^"]*)"$`, s.opens)
	sc.Then(`^"([^"]*)" can be added to the Home Screen as "([^"]*)"$`, s.addsToHomeScreen)
	sc.Then(`^"([^"]*)" has a (\d+) and a (\d+) pixel icon$`, s.hasIcons)
	sc.Then(`^the store asks me to log in at "([^"]*)"$`, s.asksToLogIn)
	sc.Then(`^the store no longer asks me to log in$`, func() error { return s.asksToLogIn("") })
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

// told checks that the store answered the last try with the one error
// message.
func (s *store) told(message string) error {
	var answer apiErrors
	if !errors.As(s.err, &answer) || len(answer) != 1 || answer[0] != message {
		return fmt.Errorf("the store said %v, want %q", s.err, message)
	}
	return nil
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
	fmt.Fprintf(part, "<!doctype html><html><head><title>%s</title></head><body><h1>%s</h1></body></html>", title, title)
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
	err := s.graphql(strings.NewReader(`{"query":"{ apps { slug name link } }"}`), "application/json", &data)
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

func (s *store) opens(address, title string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	r := httptest.NewRequest(http.MethodGet, u.Path, nil)
	r.Host = u.Host
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<title>"+title+"</title>") {
		return fmt.Errorf("opening %s gave %d %q, want the app titled %q", address, w.Code, w.Body, title)
	}
	return nil
}

func (s *store) findsNothing(address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	r := httptest.NewRequest(http.MethodGet, u.Path, nil)
	r.Host = u.Host
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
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
	r := httptest.NewRequest(http.MethodGet, address.Path, nil)
	r.Host = address.Host
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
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

// graphql posts a request to the API and decodes its data into out.
func (s *store) graphql(body io.Reader, contentType string, out any) error {
	r := httptest.NewRequest(http.MethodPost, "/graphql", body)
	r.Host = "localhost:4747"
	r.Header.Set("Content-Type", contentType)
	r.Header.Set(web.Header, "1")
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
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
