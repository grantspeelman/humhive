// Package features runs the business scenarios in *.feature with godog,
// in-process under go test, so they count toward coverage. The steps call
// the store's real HTTP handler (GraphQL included) over in-memory SQLite,
// with the fake clock and IDs. The feature files stay in the store's own
// language; the API details live here.
package features

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/web"
)

// baseURL is the store's address in the scenarios.
const baseURL = "http://localhost:4747"

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		Name:                "humhive",
		ScenarioInitializer: initializeScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"."},
			Strict:   true,
			TestingT: t,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("the feature scenarios failed")
	}
}

// app is an app as the API lists it.
type app struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Link string `json:"link"`
}

// store is one scenario's Humhive: a fresh in-memory store behind the real
// handler.
type store struct {
	handler http.Handler
	close   func() error
}

func initializeScenario(sc *godog.ScenarioContext) {
	s := &store{}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		db, err := sqlite.Memory(ctx)
		if err != nil {
			return ctx, err
		}
		clock := &fake.Clock{T: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
		s.handler = web.NewHandler(core.NewService(db, clock, &fake.IDs{}), baseURL)
		s.close = db.Close
		return ctx, nil
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		return ctx, s.close()
	})

	sc.When(`^I add an app titled "([^"]*)"$`, s.addApp)
	sc.Then(`^"([^"]*)" is listed in my apps$`, s.isListed)
	sc.Then(`^"([^"]*)" has the address "([^"]*)"$`, s.hasAddress)
	sc.Then(`^opening "([^"]*)" shows "([^"]*)"$`, s.opens)
}

// addApp deploys a one-file app with the title, as the MCP server will: a
// GraphQL multipart upload.
func (s *store) addApp(title string) error {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("operations", `{"query":"mutation($file: Upload!) { deployApp(file: $file) { slug } }","variables":{"file":null}}`)
	mw.WriteField("map", `{"0":["variables.file"]}`)
	part, _ := mw.CreateFormFile("0", "app.html")
	fmt.Fprintf(part, "<!doctype html><html><head><title>%s</title></head><body><h1>%s</h1></body></html>", title, title)
	mw.Close()
	var data struct {
		DeployApp app `json:"deployApp"`
	}
	return s.graphql(&body, mw.FormDataContentType(), &data)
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
		return fmt.Errorf("the API answered with errors: %+v", resp.Errors)
	}
	return json.Unmarshal(resp.Data, out)
}
