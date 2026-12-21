package storeclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/mcpserver"
	"github.com/grantspeelman/humhive/internal/storetest"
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
	service, _ := storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), tailnet)
	srv := httptest.NewServer(web.Loopback(web.NewHandler(service)))
	t.Cleanup(srv.Close)
	// The trailing slash is dropped.
	c, err := New(srv.URL + "/")
	require.NoError(t, err)
	return c
}

func TestDeployAndListAgainstTheRealStore(t *testing.T) {
	c := realStore(t)

	apps, err := c.Apps(t.Context())
	require.NoError(t, err)
	require.Empty(t, apps, "Apps on an empty store")
	app, err := c.Deploy(t.Context(), []byte("<title>Todo list</title><p>hi"), "")
	want := mcpserver.App{Slug: "todo-list", Name: "Todo list", Link: "https://humhive.tail-test.ts.net:8400/"}
	require.NoError(t, err)
	require.Equal(t, want, app)
	apps, err = c.Apps(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []mcpserver.App{want}, apps)
}

// Until the store has joined the tailnet, its links are null.
func TestDeployAndListBeforeTheStoreJoinsTheTailnet(t *testing.T) {
	c := realStoreOn(t, fake.NewTailnet(""))

	app, err := c.Deploy(t.Context(), []byte("<title>Todo list</title>"), "")
	apps, listErr := c.Apps(t.Context())

	want := mcpserver.App{Slug: "todo-list", Name: "Todo list"}
	assert.NoError(t, err)
	assert.Equal(t, want, app)
	assert.NoError(t, listErr)
	assert.Equal(t, []mcpserver.App{want}, apps)
}

// The store page is at the root of the store's name on the tailnet, which
// the store gives once it has joined.
func TestDomainAgainstTheRealStore(t *testing.T) {
	domain, err := realStore(t).Domain(t.Context())
	require.NoError(t, err)
	assert.Equal(t, fake.TailnetDomain, domain)
	domain, err = realStoreOn(t, fake.NewTailnet("")).Domain(t.Context())
	require.NoError(t, err)
	assert.Empty(t, domain, "Domain before joining")
}

func TestDomainPassesOnErrors(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"boom"}]}`))
	})

	domain, err := c.Domain(t.Context())
	assert.ErrorContains(t, err, "boom")
	assert.Empty(t, domain)
}

func TestUpdateAndRemoveAgainstTheRealStore(t *testing.T) {
	c := realStore(t)
	_, err := c.Deploy(t.Context(), []byte("<title>Todo list</title>"), "")
	require.NoError(t, err)

	updated, err := c.Deploy(t.Context(), []byte("<title>Chores</title>"), "todo-list")
	want := mcpserver.App{Slug: "todo-list", Name: "Chores", Link: "https://humhive.tail-test.ts.net:8400/"}
	require.NoError(t, err)
	require.Equal(t, want, updated, "Deploy with a slug")
	removed, err := c.Remove(t.Context(), "todo-list")
	require.NoError(t, err)
	require.Equal(t, want, removed)
	apps, err := c.Apps(t.Context())
	assert.NoError(t, err)
	assert.Empty(t, apps, "Apps after Remove")
}

func TestUnknownSlugsPassOnTheStoresError(t *testing.T) {
	c := realStore(t)

	_, deployErr := c.Deploy(t.Context(), []byte("<title>Todo</title>"), "nope")
	_, removeErr := c.Remove(t.Context(), "nope")

	assert.ErrorIs(t, deployErr, mcpserver.ErrNoAppToUpdate)
	assert.EqualError(t, deployErr, "the Humhive store said: "+core.ErrNoAppToUpdate.Error())
	assert.ErrorIs(t, removeErr, mcpserver.ErrNoSuchApp)
	assert.EqualError(t, removeErr, "the Humhive store said: "+core.ErrNotFound.Error())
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
		assert.Equal(t, tt.core, tt.client, "the client's message and the core's")
		assert.Equal(t, tt.mcp, tt.client, "the client's message and mcpserver's")
	}
}

func TestDeployPassesOnOtherErrors(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"errors":[{"message":"no app with that slug; omit slug to create one"},{"message":"disk on fire"}]}`))
	})

	_, err := c.Deploy(t.Context(), []byte("<title>A</title>"), "a")

	assert.ErrorContains(t, err, "disk on fire")
	assert.NotErrorIs(t, err, mcpserver.ErrNoAppToUpdate)
}

func TestRemovePassesOnOtherErrors(t *testing.T) {
	for _, body := range []string{
		`{"errors":[{"message":"disk on fire"}]}`,
		`{"errors":[{"message":"no app with that slug"},{"message":"disk on fire"}]}`,
	} {
		c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })

		_, err := c.Remove(t.Context(), "a")

		assert.ErrorContains(t, err, "the Humhive store said: ", "Remove answered %s", body)
		assert.ErrorContains(t, err, "disk on fire", "Remove answered %s", body)
		assert.NotErrorIs(t, err, mcpserver.ErrNoSuchApp, "Remove answered %s", body)
	}
}

func TestDeployPassesOnTheStoresError(t *testing.T) {
	c := realStore(t)

	_, err := c.Deploy(t.Context(), []byte("<p>no title"), "")

	assert.EqualError(t, err, "the Humhive store said: "+core.ErrNoTitle.Error())
}

func TestNewTakesOnlyHTTPURLs(t *testing.T) {
	for _, u := range []string{
		"", "127.0.0.1:4747", "ftp://localhost", "http://", "http://%zz", "file:///tmp/x",
		"http://127.0.0.1:4747?x=1", "http://127.0.0.1:4747/#top",
	} {
		_, err := New(u)
		assert.ErrorContains(t, err, "isn't an http:// or https:// URL with no query or fragment", "New(%q)", u)
	}
	for u, endpoint := range map[string]string{
		"http://127.0.0.1:4747":           "http://127.0.0.1:4747/graphql",
		"http://127.0.0.1:4747/":          "http://127.0.0.1:4747/graphql",
		"https://humhive.example.ts.net/": "https://humhive.example.ts.net/graphql",
		"http://localhost:4747/humhive":   "http://localhost:4747/humhive/graphql",
	} {
		c, err := New(u)
		if assert.NoError(t, err, "New(%q)", u) {
			assert.Equal(t, endpoint, c.endpoint, "New(%q)", u)
			assert.Equal(t, Timeout, c.http.Timeout, "New(%q)", u)
		}
	}
}

func TestUnreachableStore(t *testing.T) {
	// Nothing listens on port 1.
	url := "http://127.0.0.1:1"
	c, _ := New(url)

	_, err := c.Apps(t.Context())

	assert.ErrorContains(t, err, "the Humhive store isn't running at "+url)
	assert.ErrorContains(t, err, "start it with `humhive serve`")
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

// stubDeploy deploys <title>A</title>, as an update of slug unless slug is
// "", to a stub store that answers with app a, and returns the request the
// stub got.
func stubDeploy(t *testing.T, slug string) *http.Request {
	t.Helper()
	c, got := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"deployApp":{"slug":"a","name":"A","link":"l"}}}`))
	})

	_, err := c.Deploy(t.Context(), []byte("<title>A</title>"), slug)
	require.NoError(t, err)
	return <-got
}

func TestRequestsCarryTheHeaderAndTheUpload(t *testing.T) {
	r := stubDeploy(t, "")

	assert.Equal(t, "/graphql", r.URL.Path)
	assert.Equal(t, "1", r.Header.Get("X-Humhive"))
	ops := r.FormValue("operations")
	assert.Contains(t, ops, "deployApp(file: $file, slug: $slug)")
	assert.Contains(t, ops, `"variables":{"file":null,"slug":null}`, "want a new app (a null slug)")
	assert.Equal(t, `{"0":["variables.file"]}`, r.FormValue("map"))
	if f := r.MultipartForm.File["0"]; assert.Len(t, f, 1) {
		assert.Equal(t, "app.html", f[0].Filename)
		assert.Equal(t, int64(len("<title>A</title>")), f[0].Size)
	}
}

func TestUpdateSendsTheSlug(t *testing.T) {
	r := stubDeploy(t, "a")

	assert.Contains(t, r.FormValue("operations"), `"variables":{"file":null,"slug":"a"}`)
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
	assert.NoError(t, err)
	assert.Equal(t, mcpserver.App{Slug: "a", Name: "A", Link: "l"}, app)
	assert.Equal(t, "1", r.Header.Get("X-Humhive"))
	assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
	assert.Contains(t, string(body), "removeApp(slug: $slug)")
	assert.Contains(t, string(body), `"variables":{"slug":"a"}`)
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

		assert.ErrorContains(t, err, want, tt.name)
	}
}

func TestCutOffAnswer(t *testing.T) {
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte(`{"data"`))
	})

	_, err := c.Apps(t.Context())

	assert.ErrorContains(t, err, "didn't answer in full")
}

func TestARequestThatCantBeBuilt(t *testing.T) {
	c := &Client{url: "x", endpoint: "://bad", http: http.DefaultClient}

	_, err := c.Apps(context.Background())

	assert.ErrorContains(t, err, "can't call the Humhive store at x")
}

func TestDeployWithoutAnApp(t *testing.T) {
	for _, body := range []string{`{"data":null}`, `{"data":{"deployApp":{"slug":"","name":"A","link":"l"}}}`} {
		c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) })

		app, err := c.Deploy(t.Context(), []byte("<title>A</title>"), "")

		assert.ErrorContains(t, err, "answered without the app's slug", "Deploy answered %s", body)
		assert.Zero(t, app, "Deploy answered %s", body)
	}
}

func TestSlowStore(t *testing.T) {
	release := make(chan struct{})
	c, _ := stub(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	defer close(release)
	c.http.Timeout = 50 * time.Millisecond

	_, err := c.Apps(t.Context())

	assert.ErrorContains(t, err, "the Humhive store at "+c.url+" didn't answer in time (50ms)")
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

	require.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "isn't running")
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
		assert.ErrorIs(t, err, mcpserver.ErrNotYours, "%s of someone else's app", name)
		assert.EqualError(t, err, want, "%s of someone else's app", name)
	}
}
