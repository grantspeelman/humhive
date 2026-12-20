package gql

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
	"github.com/grantspeelman/humhive/internal/storetest"
)

// newServiceOn returns a service over an empty in-memory store, on a fake
// tailnet it has joined as domain ("" for not yet).
func newServiceOn(t *testing.T, domain string) *core.Service {
	t.Helper()
	service, _ := storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), fake.NewTailnet(domain))
	return service
}

func newService(t *testing.T) *core.Service {
	t.Helper()
	return newServiceOn(t, fake.TailnetDomain)
}

type response struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func do(t *testing.T, h http.Handler, r *http.Request) response {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var resp response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp), "response %d %q isn't JSON", w.Code, w.Body)
	return resp
}

func upload(t *testing.T, doc string) *http.Request {
	t.Helper()
	return uploadTo(t, doc, nil)
}

// uploadTo uploads doc as the app with the slug, or a new app for nil.
func uploadTo(t *testing.T, doc string, slug *string) *http.Request {
	t.Helper()
	operations, _ := json.Marshal(map[string]any{
		"query":     "mutation($f: Upload!, $s: String) { deployApp(file: $f, slug: $s) { slug name link } }",
		"variables": map[string]any{"f": nil, "s": slug},
	})
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("operations", string(operations))
	mw.WriteField("map", `{"0":["variables.f"]}`)
	part, _ := mw.CreateFormFile("0", "app.html")
	part.Write([]byte(doc))
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/graphql", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r
}

func query(q string) *http.Request {
	body, _ := json.Marshal(map[string]string{"query": q})
	r := httptest.NewRequest(http.MethodPost, "/graphql", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func TestDeployThenList(t *testing.T) {
	h := NewHandler(newService(t))

	deployed := do(t, h, upload(t, "<title>Todo list</title>"))
	listed := do(t, h, query(`{ apps { slug name link } }`))

	assert.Equal(t, `{"deployApp":{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}}`, string(deployed.Data), "deployApp, errors: %v", deployed.Errors)
	assert.Equal(t, `{"apps":[{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}]}`, string(listed.Data), "apps, errors: %v", listed.Errors)
}

func TestLinkIsNullBeforeJoiningTheTailnet(t *testing.T) {
	h := NewHandler(newServiceOn(t, ""))

	deployed := do(t, h, upload(t, "<title>Todo list</title>"))
	listed := do(t, h, query(`{ apps { slug link } }`))

	assert.Equal(t, `{"deployApp":{"slug":"todo-list","name":"Todo list","link":null}}`, string(deployed.Data), "deployApp, errors: %v", deployed.Errors)
	assert.Equal(t, `{"apps":[{"slug":"todo-list","link":null}]}`, string(listed.Data), "apps, errors: %v", listed.Errors)
}

// While the store waits for the owner's Tailscale login, the tailnet query
// gives the login link; once it has joined, its domain and no link (D39).
func TestTailnetGivesTheLoginLinkUntilTheStoreJoins(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	require.NoError(t, err)
	defer store.Close()
	tailnet := fake.NewTailnet("")
	h := NewHandler(core.NewService(store, &fake.Clock{}, &fake.IDs{}, tailnet))
	ask := func() string {
		t.Helper()
		resp := do(t, h, query(`{ tailnet { loginLink domain } }`))
		require.Empty(t, resp.Errors)
		return string(resp.Data)
	}

	assert.Equal(t, `{"tailnet":{"loginLink":null,"domain":null}}`, ask(), "while starting")
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	assert.Equal(t, `{"tailnet":{"loginLink":"https://login.tailscale.com/a/abc123","domain":null}}`, ask(), "waiting for the login")
	tailnet.Join(fake.TailnetDomain)
	assert.Equal(t, `{"tailnet":{"loginLink":null,"domain":"humhive.tail-test.ts.net"}}`, ask(), "joined")
}

func TestDeployWithoutATitleIsAnErrorAskingForOne(t *testing.T) {
	h := NewHandler(newService(t))

	resp := do(t, h, upload(t, "<h1>Untitled</h1>"))

	require.Len(t, resp.Errors, 1)
	assert.Equal(t, core.ErrNoTitle.Error(), resp.Errors[0].Message)
}

func TestUploadsAreCapped(t *testing.T) {
	h := NewHandler(newService(t))

	resp := do(t, h, upload(t, "<title>Big</title>"+strings.Repeat("x", MaxUploadSize)))

	assert.NotEmpty(t, resp.Errors, "an upload over the cap was accepted")
}

func TestGetIsNotAllowed(t *testing.T) {
	h := NewHandler(newService(t))
	w := httptest.NewRecorder()

	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/graphql?query={apps{slug}}", nil))

	assert.NotEqual(t, http.StatusOK, w.Code, "GET /graphql, want an error")
}

func TestDeployWithASlugUpdatesThatApp(t *testing.T) {
	h := NewHandler(newService(t))
	do(t, h, upload(t, "<title>Todo list</title>"))
	slug := "todo-list"

	updated := do(t, h, uploadTo(t, "<title>Chores</title>", &slug))
	listed := do(t, h, query(`{ apps { slug name link } }`))

	// The name follows the new <title>; the slug and link stay.
	assert.Equal(t, `{"deployApp":{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}}`, string(updated.Data), "deployApp, errors: %v", updated.Errors)
	assert.Equal(t, `{"apps":[{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}]}`, string(listed.Data), "apps, errors: %v", listed.Errors)
}

func TestDeployWithAnUnknownSlugIsAnError(t *testing.T) {
	h := NewHandler(newService(t))
	slug := "nope"

	resp := do(t, h, uploadTo(t, "<title>Todo list</title>", &slug))
	listed := do(t, h, query(`{ apps { slug } }`))

	require.Len(t, resp.Errors, 1)
	assert.Equal(t, "no app with that slug; omit slug to create one", resp.Errors[0].Message)
	assert.Equal(t, `{"apps":[]}`, string(listed.Data))
}

// An empty slug is a slug like any other, so no app has it (D31); only a
// missing or null slug adds a new app.
func TestDeployWithAnEmptySlugIsAnUnknownSlug(t *testing.T) {
	h := NewHandler(newService(t))
	slug := ""

	resp := do(t, h, uploadTo(t, "<title>Todo list</title>", &slug))
	listed := do(t, h, query(`{ apps { slug } }`))

	require.Len(t, resp.Errors, 1)
	assert.Equal(t, core.ErrNoAppToUpdate.Error(), resp.Errors[0].Message)
	assert.Equal(t, `{"apps":[]}`, string(listed.Data))
}

func TestRemoveApp(t *testing.T) {
	h := NewHandler(newService(t))
	do(t, h, upload(t, "<title>Todo list</title>"))

	removed := do(t, h, query(`mutation { removeApp(slug: "todo-list") { slug name } }`))
	listed := do(t, h, query(`{ apps { slug } }`))
	again := do(t, h, query(`mutation { removeApp(slug: "todo-list") { slug } }`))

	assert.Equal(t, `{"removeApp":{"slug":"todo-list","name":"Todo list"}}`, string(removed.Data), "removeApp, errors: %v", removed.Errors)
	assert.Equal(t, `{"apps":[]}`, string(listed.Data))
	require.Len(t, again.Errors, 1, "removeApp again")
	assert.Equal(t, core.ErrNotFound.Error(), again.Errors[0].Message, "removeApp again")
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error)       { return 0, errors.New("disk on fire") }
func (failingReader) Seek(int64, int) (int64, error) { return 0, nil }

func TestDeployAppReportsAnUnreadableUpload(t *testing.T) {
	r := &mutationResolver{&Resolver{service: newService(t)}}

	_, err := r.DeployApp(t.Context(), graphql.Upload{File: failingReader{}}, nil)

	assert.ErrorContains(t, err, "disk on fire")
}

var _ io.ReadSeeker = failingReader{}
