package storeclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/web"
)

// realStore starts the store's real handler over in-memory SQLite, on a fake
// tailnet it has joined, and returns a client of it.
func realStore(t *testing.T) *Client {
	t.Helper()
	return realStoreOn(t, fake.NewTailnet(fake.TailnetDomain))
}

// realStoreOn is realStore on the given tailnet.
func realStoreOn(t *testing.T, tailnet *fake.Tailnet) *Client {
	t.Helper()
	db, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	service := core.NewService(db, &fake.Clock{T: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}, &fake.IDs{}, tailnet)
	srv := httptest.NewServer(web.Loopback(web.NewHandler(service)))
	t.Cleanup(srv.Close)
	// The trailing slash is dropped.
	c, err := New(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDeployAndListAgainstTheRealStore(t *testing.T) {
	c := realStore(t)

	apps, err := c.Apps(t.Context())
	if err != nil || len(apps) != 0 {
		t.Fatalf("Apps on an empty store = %v, %v; want none", apps, err)
	}
	app, err := c.Deploy(t.Context(), []byte("<title>Todo list</title><p>hi"), "")
	want := mcpserver.App{Slug: "todo-list", Name: "Todo list", Link: "https://humhive.tail-test.ts.net:8400/"}
	if err != nil || app != want {
		t.Fatalf("Deploy = %+v, %v; want %+v", app, err, want)
	}
	apps, err = c.Apps(t.Context())
	if err != nil || len(apps) != 1 || apps[0] != want {
		t.Errorf("Apps = %+v, %v; want the app", apps, err)
	}
}

// Until the store has joined the tailnet, its links are null.
func TestDeployAndListBeforeTheStoreJoinsTheTailnet(t *testing.T) {
	c := realStoreOn(t, fake.NewTailnet(""))

	app, err := c.Deploy(t.Context(), []byte("<title>Todo list</title>"), "")
	apps, listErr := c.Apps(t.Context())

	want := mcpserver.App{Slug: "todo-list", Name: "Todo list"}
	if err != nil || app != want || listErr != nil || len(apps) != 1 || apps[0] != want {
		t.Errorf("Deploy = %+v, %v; Apps = %+v, %v; want %+v without a link", app, err, apps, listErr, want)
	}
}

// The store page is at the root of the store's name on the tailnet, which
// the store gives once it has joined.
func TestDomainAgainstTheRealStore(t *testing.T) {
	if domain, err := realStore(t).Domain(t.Context()); err != nil || domain != fake.TailnetDomain {
		t.Errorf("Domain = %q, %v; want %q", domain, err, fake.TailnetDomain)
	}
	if domain, err := realStoreOn(t, fake.NewTailnet("")).Domain(t.Context()); err != nil || domain != "" {
		t.Errorf("Domain before joining = %q, %v; want none", domain, err)
	}
}

func TestDomainPassesOnErrors(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"boom"}]}`))
	})

	if domain, err := c.Domain(t.Context()); err == nil || domain != "" || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Domain = %q, %v; want the store's error", domain, err)
	}
}

func TestUpdateAndRemoveAgainstTheRealStore(t *testing.T) {
	c := realStore(t)
	if _, err := c.Deploy(t.Context(), []byte("<title>Todo list</title>"), ""); err != nil {
		t.Fatal(err)
	}

	updated, err := c.Deploy(t.Context(), []byte("<title>Chores</title>"), "todo-list")
	want := mcpserver.App{Slug: "todo-list", Name: "Chores", Link: "https://humhive.tail-test.ts.net:8400/"}
	if err != nil || updated != want {
		t.Fatalf("Deploy with a slug = %+v, %v; want %+v", updated, err, want)
	}
	removed, err := c.Remove(t.Context(), "todo-list")
	if err != nil || removed != want {
		t.Fatalf("Remove = %+v, %v; want %+v", removed, err, want)
	}
	if apps, err := c.Apps(t.Context()); err != nil || len(apps) != 0 {
		t.Errorf("Apps after Remove = %+v, %v; want none", apps, err)
	}
}

func TestUnknownSlugsPassOnTheStoresError(t *testing.T) {
	c := realStore(t)

	_, deployErr := c.Deploy(t.Context(), []byte("<title>Todo</title>"), "nope")
	_, removeErr := c.Remove(t.Context(), "nope")

	if want := "the Humhive store said: " + core.ErrNoAppToUpdate.Error(); !errors.Is(deployErr, mcpserver.ErrNoAppToUpdate) ||
		deployErr.Error() != want {
		t.Errorf("Deploy with an unknown slug = %v, want %q, an ErrNoAppToUpdate", deployErr, want)
	}
	if want := "the Humhive store said: " + core.ErrNotFound.Error(); !errors.Is(removeErr, mcpserver.ErrNoSuchApp) ||
		removeErr.Error() != want {
		t.Errorf("Remove of an unknown slug = %v, want %q, an ErrNoSuchApp", removeErr, want)
	}
}

// The client knows the store's not-found and not-yours messages by heart
// (schema.graphql documents them); they must stay the core's, and the
// mcpserver errors'.
func TestNotFoundMessagesAreTheStores(t *testing.T) {
	for _, tt := range []struct{ client, core, mcp string }{
		{noAppToUpdate, core.ErrNoAppToUpdate.Error(), mcpserver.ErrNoAppToUpdate.Error()},
		{noSuchApp, core.ErrNotFound.Error(), mcpserver.ErrNoSuchApp.Error()},
		{notYours, core.ErrNotYours.Error(), mcpserver.ErrNotYours.Error()},
	} {
		if tt.client != tt.core || tt.client != tt.mcp {
			t.Errorf("client message %q, core's %q, mcpserver's %q; want them the same", tt.client, tt.core, tt.mcp)
		}
	}
}

func TestDeployPassesOnOtherErrors(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"no app with that slug; omit slug to create one"},{"message":"disk on fire"}]}`))
	})

	_, err := c.Deploy(t.Context(), []byte("<title>A</title>"), "a")

	if err == nil || errors.Is(err, mcpserver.ErrNoAppToUpdate) || !strings.Contains(err.Error(), "disk on fire") {
		t.Errorf("Deploy = %v, want the store's errors, not ErrNoAppToUpdate", err)
	}
}

func TestRemovePassesOnOtherErrors(t *testing.T) {
	for _, body := range []string{
		`{"errors":[{"message":"disk on fire"}]}`,
		`{"errors":[{"message":"no app with that slug"},{"message":"disk on fire"}]}`,
	} {
		c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })

		_, err := c.Remove(t.Context(), "a")

		if err == nil || errors.Is(err, mcpserver.ErrNoSuchApp) || !strings.Contains(err.Error(), "the Humhive store said: ") ||
			!strings.Contains(err.Error(), "disk on fire") {
			t.Errorf("Remove answered %s = %v, want the store's error, not ErrNoSuchApp", body, err)
		}
	}
}

func TestDeployPassesOnTheStoresError(t *testing.T) {
	c := realStore(t)

	_, err := c.Deploy(t.Context(), []byte("<p>no title"), "")

	if err == nil || err.Error() != "the Humhive store said: "+core.ErrNoTitle.Error() {
		t.Errorf("Deploy without a <title> = %v, want the store's error asking for one", err)
	}
}

func TestNewTakesOnlyHTTPURLs(t *testing.T) {
	for _, u := range []string{
		"", "127.0.0.1:4747", "ftp://localhost", "http://", "http://%zz", "file:///tmp/x",
		"http://127.0.0.1:4747?x=1", "http://127.0.0.1:4747/#top",
	} {
		if _, err := New(u); err == nil || !strings.Contains(err.Error(), "isn't an http:// or https:// URL with no query or fragment") {
			t.Errorf("New(%q) = %v, want an error", u, err)
		}
	}
	for u, endpoint := range map[string]string{
		"http://127.0.0.1:4747":           "http://127.0.0.1:4747/graphql",
		"http://127.0.0.1:4747/":          "http://127.0.0.1:4747/graphql",
		"https://humhive.example.ts.net/": "https://humhive.example.ts.net/graphql",
		"http://localhost:4747/humhive":   "http://localhost:4747/humhive/graphql",
	} {
		if c, err := New(u); err != nil || c.endpoint != endpoint || c.http.Timeout != Timeout {
			t.Errorf("New(%q) = %+v, %v; want endpoint %s and the timeout", u, c, err, endpoint)
		}
	}
}

func TestUnreachableStore(t *testing.T) {
	// Nothing listens on port 1.
	url := "http://127.0.0.1:1"
	c, _ := New(url)

	_, err := c.Apps(t.Context())

	if err == nil || !strings.Contains(err.Error(), "the Humhive store isn't running at "+url) ||
		!strings.Contains(err.Error(), "start it with `humhive serve`") {
		t.Errorf("Apps with no store = %v, want the not-running error", err)
	}
}

// stub returns a client of a server that runs handler, and the requests it
// got.
func stub(t *testing.T, handler http.HandlerFunc) (*Client, chan *http.Request) {
	t.Helper()
	got := make(chan *http.Request, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseMultipartForm(1 << 20)
		got <- r
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	c, _ := New(srv.URL)
	return c, got
}

func TestRequestsCarryTheHeaderAndTheUpload(t *testing.T) {
	c, got := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"deployApp":{"slug":"a","name":"A","link":"l"}}}`))
	})

	if _, err := c.Deploy(t.Context(), []byte("<title>A</title>"), ""); err != nil {
		t.Fatal(err)
	}

	r := <-got
	if r.URL.Path != "/graphql" || r.Header.Get("X-Humhive") != "1" {
		t.Errorf("request to %s with X-Humhive %q, want /graphql and 1", r.URL.Path, r.Header.Get("X-Humhive"))
	}
	if ops := r.FormValue("operations"); !strings.Contains(ops, "deployApp(file: $file, slug: $slug)") ||
		!strings.Contains(ops, `"variables":{"file":null,"slug":null}`) {
		t.Errorf("operations = %q, want a new app (a null slug)", ops)
	}
	if m := r.FormValue("map"); m != `{"0":["variables.file"]}` {
		t.Errorf("map = %q", m)
	}
	if f := r.MultipartForm.File["0"]; len(f) != 1 || f[0].Filename != "app.html" || f[0].Size != int64(len("<title>A</title>")) {
		t.Errorf("file part = %+v, want app.html with the HTML", f)
	}
}

func TestUpdateSendsTheSlug(t *testing.T) {
	c, got := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"deployApp":{"slug":"a","name":"A","link":"l"}}}`))
	})

	if _, err := c.Deploy(t.Context(), []byte("<title>A</title>"), "a"); err != nil {
		t.Fatal(err)
	}

	if ops := (<-got).FormValue("operations"); !strings.Contains(ops, `"variables":{"file":null,"slug":"a"}`) {
		t.Errorf("operations = %q, want the slug", ops)
	}
}

func TestRemoveSendsTheSlug(t *testing.T) {
	bodies := make(chan []byte, 1)
	c, got := stub(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- body
		w.Write([]byte(`{"data":{"removeApp":{"slug":"a","name":"A","link":"l"}}}`))
	})

	app, err := c.Remove(t.Context(), "a")

	r, body := <-got, <-bodies
	if err != nil || app != (mcpserver.App{Slug: "a", Name: "A", Link: "l"}) {
		t.Errorf("Remove = %+v, %v; want the app", app, err)
	}
	if r.Header.Get("X-Humhive") != "1" || r.Header.Get("Content-Type") != "application/json" ||
		!strings.Contains(string(body), "removeApp(slug: $slug)") || !strings.Contains(string(body), `"variables":{"slug":"a"}`) {
		t.Errorf("request %v with body %s, want the removeApp mutation for a", r.Header, body)
	}
}

func TestOddAnswers(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"refused", http.StatusForbidden, "humhive: the API needs the header X-Humhive: 1\n",
			"the Humhive store at %s answered 403 Forbidden: humhive: the API needs the header X-Humhive: 1"},
		{"not JSON", http.StatusOK, "<html>", "answered 200 OK: <html>"},
		{"errors with a status", http.StatusUnprocessableEntity, `{"errors":[{"message":"one"},{"message":"two"}]}`,
			"the Humhive store said: one; two"},
		{"no data", http.StatusOK, `{}`, "with data this humhive doesn't understand"},
		{"wrong data", http.StatusOK, `{"data":{"apps":"x"}}`, "with data this humhive doesn't understand"},
	}
	for _, tt := range tests {
		c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tt.status)
			w.Write([]byte(tt.body))
		})
		want := strings.ReplaceAll(tt.want, "%s", c.url)

		_, err := c.Apps(t.Context())

		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: Apps = %v, want an error with %q", tt.name, err, want)
		}
	}
}

func TestCutOffAnswer(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte(`{"data"`))
	})

	_, err := c.Apps(t.Context())

	if err == nil || !strings.Contains(err.Error(), "didn't answer in full") {
		t.Errorf("Apps = %v, want the cut-off error", err)
	}
}

func TestARequestThatCantBeBuilt(t *testing.T) {
	c := &Client{url: "x", endpoint: "://bad", http: http.DefaultClient}

	_, err := c.Apps(context.Background())

	if err == nil || !strings.Contains(err.Error(), "can't call the Humhive store at x") {
		t.Errorf("Apps = %v, want the request error", err)
	}
}

func TestDeployWithoutAnApp(t *testing.T) {
	for _, body := range []string{`{"data":null}`, `{"data":{"deployApp":{"slug":"","name":"A","link":"l"}}}`} {
		c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })

		app, err := c.Deploy(t.Context(), []byte("<title>A</title>"), "")

		if err == nil || !strings.Contains(err.Error(), "answered without the app's slug") || app != (mcpserver.App{}) {
			t.Errorf("Deploy answered %s = %+v, %v; want an error and no app", body, app, err)
		}
	}
}

func TestSlowStore(t *testing.T) {
	release := make(chan struct{})
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release)
	c.http.Timeout = 50 * time.Millisecond

	_, err := c.Apps(t.Context())

	if err == nil || !strings.Contains(err.Error(), "the Humhive store at "+c.url+" didn't answer in time (50ms)") {
		t.Errorf("Apps on a slow store = %v, want the timeout error", err)
	}
}

func TestCancelledCall(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		// With the body read, the server notices the client hanging up.
		io.Copy(io.Discard, r.Body)
		cancel()
		<-r.Context().Done()
	})

	_, err := c.Apps(ctx)

	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "isn't running") {
		t.Errorf("Apps when cancelled = %v, want context.Canceled as it is", err)
	}
}

// The store's laptop is the admin, who may change any app, so the store
// itself never answers the client that an app isn't theirs yet; a stub does.
// TestNotFoundMessagesAreTheStores checks the message is the core's.
func TestSomeoneElsesAppPassesOnTheStoresError(t *testing.T) {
	answer := func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"that app isn't yours; only its owner or the admin can change it"}],"data":null}`))
	}
	// A stub per call: each takes one request.
	deployTo, _ := stub(t, answer)
	removeFrom, _ := stub(t, answer)

	_, deployErr := deployTo.Deploy(t.Context(), []byte("<title>Chores</title>"), "todo-list")
	_, removeErr := removeFrom.Remove(t.Context(), "todo-list")

	want := "the Humhive store said: " + core.ErrNotYours.Error()
	for name, err := range map[string]error{"Deploy": deployErr, "Remove": removeErr} {
		if !errors.Is(err, mcpserver.ErrNotYours) || err.Error() != want {
			t.Errorf("%s of someone else's app = %v, want %q, an ErrNotYours", name, err, want)
		}
	}
}
