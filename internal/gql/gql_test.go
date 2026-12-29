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

// do sends r as someone on the store's laptop, who is the admin.
func do(t *testing.T, h http.Handler, r *http.Request) response {
	t.Helper()
	return doAs(t, h, r, core.Caller{Loopback: true})
}

// doAs sends r as the caller.
func doAs(t *testing.T, h http.Handler, r *http.Request, c core.Caller) response {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r.WithContext(core.WithCaller(r.Context(), c)))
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

	assert.Equal(t, `{"deployApp":{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net:8400/"}}`, string(deployed.Data), "deployApp, errors: %v", deployed.Errors)
	assert.Equal(t, `{"apps":[{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net:8400/"}]}`, string(listed.Data), "apps, errors: %v", listed.Errors)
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

// While HTTPS certificates are off, the tailnet query says where to turn
// them on: Tailscale's one-click page, or else the DNS page.
func TestTailnetSaysWhereToTurnOnHTTPS(t *testing.T) {
	tailnet := fake.NewTailnet("")
	service, _ := storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), tailnet)
	h := NewHandler(service)
	ask := func() string {
		t.Helper()
		resp := do(t, h, query(`{ tailnet { turnOnHTTPS { link oneClick } } }`))
		require.Empty(t, resp.Errors)
		return string(resp.Data)
	}

	assert.Equal(t, `{"tailnet":{"turnOnHTTPS":null}}`, ask(), "with HTTPS on")
	tailnet.TurnHTTPSOff("https://login.tailscale.com/f/serve?node=n1")
	assert.Equal(t, `{"tailnet":{"turnOnHTTPS":{"link":"https://login.tailscale.com/f/serve?node=n1","oneClick":true}}}`, ask(), "with a link")
	tailnet.TurnHTTPSOff("")
	assert.Equal(t, `{"tailnet":{"turnOnHTTPS":{"link":"https://login.tailscale.com/admin/dns","oneClick":false}}}`, ask(), "with no link")
	// Only the admin is told.
	resp := doAs(t, h, query(`{ tailnet { turnOnHTTPS { link } } }`), sam)
	assert.Equal(t, `{"tailnet":{"turnOnHTTPS":null}}`, string(resp.Data), "for Sam: errors %+v", resp.Errors)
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
	assert.Equal(t, `{"deployApp":{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net:8400/"}}`, string(updated.Data), "deployApp, errors: %v", updated.Errors)
	assert.Equal(t, `{"apps":[{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net:8400/"}]}`, string(listed.Data), "apps, errors: %v", listed.Errors)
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

func TestMe(t *testing.T) {
	service := newService(t)
	h := NewHandler(service)
	ask := func(c core.Caller) string {
		t.Helper()
		resp := doAs(t, h, query(`{ me { login name admin } }`), c)
		require.Empty(t, resp.Errors)
		return string(resp.Data)
	}
	gman := core.Person{Login: "gman@example.com", Name: "Gman"}

	// Before the store has joined, the laptop's caller has no login.
	assert.Equal(t, `{"me":{"login":null,"name":"the laptop's owner","admin":true}}`, ask(core.Caller{Loopback: true}),
		"on the laptop before the join")
	require.NoError(t, service.Joined(t.Context(), gman))
	assert.Equal(t, `{"me":{"login":"gman@example.com","name":"Gman","admin":true}}`, ask(core.Caller{Loopback: true}),
		"on the laptop")
	assert.Equal(t, `{"me":{"login":"sam@example.com","name":"Sam","admin":false}}`,
		ask(core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}), "Sam")
}

func TestMeTellsACallerItCantTellNothing(t *testing.T) {
	h := NewHandler(newService(t))

	resp := doAs(t, h, query(`{ me { name admin } }`), core.Caller{})

	assert.Equal(t, "null", string(resp.Data), "me, want only the error")
	require.Len(t, resp.Errors, 1)
	assert.Equal(t, "the store can't tell who you are", resp.Errors[0].Message)
}

func TestAppsShowTheirOwner(t *testing.T) {
	service := newService(t)
	h := NewHandler(service)
	// Added on the laptop before the store joined: no owner yet.
	do(t, h, upload(t, "<title>Todo list</title>"))
	resp := do(t, h, query(`{ apps { owner { name } } }`))
	assert.Equal(t, `{"apps":[{"owner":null}]}`, string(resp.Data), "apps before the join, want no owner: errors %+v", resp.Errors)

	require.NoError(t, service.Joined(t.Context(), core.Person{Login: "gman@example.com", Name: "Gman"}))
	doAs(t, h, upload(t, "<title>Chores</title>"), core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}})

	resp = do(t, h, query(`{ apps { name owner { login name } } }`))
	want := `{"apps":[{"name":"Todo list","owner":{"login":"gman@example.com","name":"Gman"}},` +
		`{"name":"Chores","owner":{"login":"sam@example.com","name":"Sam"}}]}`
	assert.Equal(t, want, string(resp.Data), "apps: errors %+v", resp.Errors)
}

// Callers on the tailnet: Gman, who joined the store (joinedByGman), so is
// the admin, and Sam and Kim.
var (
	gman = core.Caller{Person: core.Person{Login: "gman@example.com", Name: "Gman"}}
	sam  = core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}
	kim  = core.Caller{Person: core.Person{Login: "kim@example.com", Name: "Kim"}}
)

// joinedByGman returns the API over a store that joined the tailnet as
// Gman, who is its admin.
func joinedByGman(t *testing.T) http.Handler {
	t.Helper()
	service := newService(t)
	require.NoError(t, service.Joined(t.Context(), gman.Person))
	return NewHandler(service)
}

func TestOnlyTheOwnerOrTheAdminChangesAnApp(t *testing.T) {
	h := joinedByGman(t)
	doAs(t, h, upload(t, "<title>Todo list</title>"), sam)
	slug := "todo-list"

	updated := doAs(t, h, uploadTo(t, "<title>Chores</title>", &slug), kim)
	removed := doAs(t, h, query(`mutation { removeApp(slug: "todo-list") { slug } }`), kim)

	want := "that app isn't yours; only its owner or the admin can change it"
	for name, resp := range map[string]response{"deployApp": updated, "removeApp": removed} {
		assert.Equal(t, "null", string(resp.Data), "%s by Kim, want only the error", name)
		if assert.Len(t, resp.Errors, 1, "%s by Kim", name) {
			assert.Equal(t, want, resp.Errors[0].Message, "%s by Kim", name)
		}
	}
	// The admin updates it, and it stays Sam's.
	do(t, h, uploadTo(t, "<title>Chores</title>", &slug))
	resp := do(t, h, query(`{ apps { name owner { name } } }`))
	assert.Equal(t, `{"apps":[{"name":"Chores","owner":{"name":"Sam"}}]}`, string(resp.Data), "apps, want Chores, Sam's: errors %+v", resp.Errors)
}

func TestShareApp(t *testing.T) {
	h := joinedByGman(t)
	doAs(t, h, upload(t, "<title>Chores</title>"), gman)
	listed := func(c core.Caller) string {
		t.Helper()
		resp := doAs(t, h, query(`{ apps { slug sharing owner { name } } }`), c)
		require.Empty(t, resp.Errors, "apps")
		return string(resp.Data)
	}

	// A new app is Just me: Sam doesn't see it.
	assert.Equal(t, `{"apps":[{"slug":"chores","sharing":"JUST_ME","owner":{"name":"Gman"}}]}`, listed(gman), "apps for Gman")
	assert.Equal(t, `{"apps":[]}`, listed(sam), "apps for Sam")

	// Shared with the family, Sam sees it, with its owner.
	shared := doAs(t, h, query(`mutation { shareApp(slug: "chores", with: FAMILY) { slug sharing } }`), gman)
	assert.Equal(t, `{"shareApp":{"slug":"chores","sharing":"FAMILY"}}`, string(shared.Data), "shareApp: errors %+v", shared.Errors)
	assert.Equal(t, `{"apps":[{"slug":"chores","sharing":"FAMILY","owner":{"name":"Gman"}}]}`, listed(sam), "apps for Sam once shared")

	// Sam can't take it back, nor share an app that isn't there.
	for mutation, want := range map[string]string{
		`mutation { shareApp(slug: "chores", with: JUST_ME) { slug } }`: "that app isn't yours; only its owner or the admin can change it",
		`mutation { shareApp(slug: "nope", with: JUST_ME) { slug } }`:   "no app with that slug",
	} {
		resp := doAs(t, h, query(mutation), sam)
		assert.Equal(t, "null", string(resp.Data), "%s by Sam, want only the error", mutation)
		if assert.Len(t, resp.Errors, 1, "%s by Sam", mutation) {
			assert.Equal(t, want, resp.Errors[0].Message, "%s by Sam", mutation)
		}
	}
	assert.Contains(t, listed(sam), `"sharing":"FAMILY"`, "apps for Sam after the refusal, want chores still shared with the family")
}

// An owner's display name is whatever they set in Tailscale, markup and
// all: the API gives it back as it is, as text, for clients to show as
// text.
func TestAnOwnersNameWithMarkupComesBackAsItIs(t *testing.T) {
	service := newService(t)
	h := NewHandler(service)
	name := `<b>Sam</b><script>x</script>`
	doAs(t, h, upload(t, "<title>Chores</title>"), core.Caller{Person: core.Person{Login: "sam@example.com", Name: name}})

	resp := do(t, h, query(`{ apps { owner { name } } }`))

	var data struct {
		Apps []struct {
			Owner struct {
				Name string `json:"name"`
			} `json:"owner"`
		} `json:"apps"`
	}
	require.NoError(t, json.Unmarshal(resp.Data, &data), "apps: errors %+v", resp.Errors)
	require.Len(t, data.Apps, 1, "apps: errors %+v", resp.Errors)
	assert.Equal(t, name, data.Apps[0].Owner.Name, "the owner's name")
}

func TestLettingSomeoneIn(t *testing.T) {
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	service, _ := storetest.NewService(t, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), tailnet)
	require.NoError(t, service.Joined(t.Context(), gman.Person))
	h := NewHandler(service)
	fields := `{ usersPage machinesPage turnOnHTTPS { link oneClick } started joined { name owner { login name } } storePage }`
	ask := func(q string) string {
		t.Helper()
		resp := doAs(t, h, query(q), gman)
		require.Empty(t, resp.Errors, q)
		return string(resp.Data)
	}

	assert.Equal(t, `{"letSomeoneIn":{"usersPage":"https://login.tailscale.com/admin/users","machinesPage":"https://login.tailscale.com/admin/machines","turnOnHTTPS":null,"started":false,"joined":null,"storePage":"https://humhive.tail-test.ts.net/"}}`,
		ask(`{ letSomeoneIn `+fields+` }`), "before starting")
	tailnet.TurnHTTPSOff("https://login.tailscale.com/f/serve?node=n1")
	assert.Equal(t, `{"startLettingSomeoneIn":{"usersPage":"https://login.tailscale.com/admin/users","machinesPage":"https://login.tailscale.com/admin/machines","turnOnHTTPS":{"link":"https://login.tailscale.com/f/serve?node=n1","oneClick":true},"started":true,"joined":null,"storePage":"https://humhive.tail-test.ts.net/"}}`,
		ask(`mutation { startLettingSomeoneIn `+fields+` }`), "once started, with HTTPS off")
	// A name with markup comes back as it is, as text.
	tailnet.AddDevice(core.Device{ID: "n2", Name: "Family phone", Owner: core.Person{Login: "sam@example.com", Name: "<b>Sam</b>"}})
	assert.Equal(t, `{"letSomeoneIn":{"usersPage":"https://login.tailscale.com/admin/users","machinesPage":"https://login.tailscale.com/admin/machines","turnOnHTTPS":{"link":"https://login.tailscale.com/f/serve?node=n1","oneClick":true},"started":true,"joined":{"name":"Family phone","owner":{"login":"sam@example.com","name":"\u003cb\u003eSam\u003c/b\u003e"}},"storePage":"https://humhive.tail-test.ts.net/"}}`,
		ask(`{ letSomeoneIn `+fields+` }`), "once Sam's phone joined")
}

func TestOnlyTheAdminLetsSomeoneIn(t *testing.T) {
	h := joinedByGman(t)

	for _, q := range []string{`{ letSomeoneIn { started } }`, `mutation { startLettingSomeoneIn { started } }`} {
		resp := doAs(t, h, query(q), sam)
		assert.Equal(t, "null", string(resp.Data), "%s by Sam, want only the error", q)
		if assert.Len(t, resp.Errors, 1, "%s by Sam", q) {
			assert.Equal(t, "only the admin can let someone in", resp.Errors[0].Message, "%s by Sam", q)
		}
	}
}
