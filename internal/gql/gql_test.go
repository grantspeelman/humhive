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
	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/sqlite"
)

// newServiceOn returns a service over an empty in-memory store, on a fake
// tailnet it has joined as domain ("" for not yet).
func newServiceOn(t *testing.T, domain string) *core.Service {
	t.Helper()
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return core.NewService(store, &fake.Clock{T: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)}, &fake.IDs{}, fake.NewTailnet(domain))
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
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("response %d %q isn't JSON: %v", w.Code, w.Body, err)
	}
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

	if want := `{"deployApp":{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}}`; string(deployed.Data) != want {
		t.Errorf("deployApp = %s %v, want %s", deployed.Data, deployed.Errors, want)
	}
	if want := `{"apps":[{"slug":"todo-list","name":"Todo list","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}]}`; string(listed.Data) != want {
		t.Errorf("apps = %s %v, want %s", listed.Data, listed.Errors, want)
	}
}

func TestLinkIsNullBeforeJoiningTheTailnet(t *testing.T) {
	h := NewHandler(newServiceOn(t, ""))

	deployed := do(t, h, upload(t, "<title>Todo list</title>"))
	listed := do(t, h, query(`{ apps { slug link } }`))

	if want := `{"deployApp":{"slug":"todo-list","name":"Todo list","link":null}}`; string(deployed.Data) != want {
		t.Errorf("deployApp = %s %v, want %s", deployed.Data, deployed.Errors, want)
	}
	if want := `{"apps":[{"slug":"todo-list","link":null}]}`; string(listed.Data) != want {
		t.Errorf("apps = %s %v, want %s", listed.Data, listed.Errors, want)
	}
}

// While the store waits for the owner's Tailscale login, the tailnet query
// gives the login link; once it has joined, its domain and no link (D39).
func TestTailnetGivesTheLoginLinkUntilTheStoreJoins(t *testing.T) {
	store, err := sqlite.Memory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tailnet := fake.NewTailnet("")
	h := NewHandler(core.NewService(store, &fake.Clock{}, &fake.IDs{}, tailnet))
	ask := func() string {
		t.Helper()
		resp := do(t, h, query(`{ tailnet { loginLink domain } }`))
		if len(resp.Errors) > 0 {
			t.Fatalf("errors = %+v", resp.Errors)
		}
		return string(resp.Data)
	}

	if got, want := ask(), `{"tailnet":{"loginLink":null,"domain":null}}`; got != want {
		t.Errorf("while starting: %s, want %s", got, want)
	}
	tailnet.ShowLoginLink("https://login.tailscale.com/a/abc123")
	if got, want := ask(), `{"tailnet":{"loginLink":"https://login.tailscale.com/a/abc123","domain":null}}`; got != want {
		t.Errorf("waiting for the login: %s, want %s", got, want)
	}
	tailnet.Join(fake.TailnetDomain)
	if got, want := ask(), `{"tailnet":{"loginLink":null,"domain":"humhive.tail-test.ts.net"}}`; got != want {
		t.Errorf("joined: %s, want %s", got, want)
	}
}

func TestDeployWithoutATitleIsAnErrorAskingForOne(t *testing.T) {
	h := NewHandler(newService(t))

	resp := do(t, h, upload(t, "<h1>Untitled</h1>"))

	if len(resp.Errors) != 1 || resp.Errors[0].Message != core.ErrNoTitle.Error() {
		t.Errorf("errors = %+v, want %q", resp.Errors, core.ErrNoTitle)
	}
}

func TestUploadsAreCapped(t *testing.T) {
	h := NewHandler(newService(t))

	resp := do(t, h, upload(t, "<title>Big</title>"+strings.Repeat("x", MaxUploadSize)))

	if len(resp.Errors) == 0 {
		t.Error("an upload over the cap was accepted")
	}
}

func TestGetIsNotAllowed(t *testing.T) {
	h := NewHandler(newService(t))
	w := httptest.NewRecorder()

	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/graphql?query={apps{slug}}", nil))

	if w.Code == http.StatusOK {
		t.Errorf("GET /graphql = %d, want an error", w.Code)
	}
}

func TestDeployWithASlugUpdatesThatApp(t *testing.T) {
	h := NewHandler(newService(t))
	do(t, h, upload(t, "<title>Todo list</title>"))
	slug := "todo-list"

	updated := do(t, h, uploadTo(t, "<title>Chores</title>", &slug))
	listed := do(t, h, query(`{ apps { slug name link } }`))

	// The name follows the new <title>; the slug and link stay.
	if want := `{"deployApp":{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}}`; string(updated.Data) != want {
		t.Errorf("deployApp = %s %v, want %s", updated.Data, updated.Errors, want)
	}
	if want := `{"apps":[{"slug":"todo-list","name":"Chores","link":"https://humhive.tail-test.ts.net/apps/todo-list/"}]}`; string(listed.Data) != want {
		t.Errorf("apps = %s %v, want %s", listed.Data, listed.Errors, want)
	}
}

func TestDeployWithAnUnknownSlugIsAnError(t *testing.T) {
	h := NewHandler(newService(t))
	slug := "nope"

	resp := do(t, h, uploadTo(t, "<title>Todo list</title>", &slug))
	listed := do(t, h, query(`{ apps { slug } }`))

	if want := "no app with that slug; omit slug to create one"; len(resp.Errors) != 1 || resp.Errors[0].Message != want {
		t.Errorf("errors = %+v, want %q", resp.Errors, want)
	}
	if want := `{"apps":[]}`; string(listed.Data) != want {
		t.Errorf("apps = %s, want %s", listed.Data, want)
	}
}

// An empty slug is a slug like any other, so no app has it (D31); only a
// missing or null slug adds a new app.
func TestDeployWithAnEmptySlugIsAnUnknownSlug(t *testing.T) {
	h := NewHandler(newService(t))
	slug := ""

	resp := do(t, h, uploadTo(t, "<title>Todo list</title>", &slug))
	listed := do(t, h, query(`{ apps { slug } }`))

	if want := core.ErrNoAppToUpdate.Error(); len(resp.Errors) != 1 || resp.Errors[0].Message != want {
		t.Errorf("errors = %+v, want %q", resp.Errors, want)
	}
	if want := `{"apps":[]}`; string(listed.Data) != want {
		t.Errorf("apps = %s, want %s", listed.Data, want)
	}
}

func TestRemoveApp(t *testing.T) {
	h := NewHandler(newService(t))
	do(t, h, upload(t, "<title>Todo list</title>"))

	removed := do(t, h, query(`mutation { removeApp(slug: "todo-list") { slug name } }`))
	listed := do(t, h, query(`{ apps { slug } }`))
	again := do(t, h, query(`mutation { removeApp(slug: "todo-list") { slug } }`))

	if want := `{"removeApp":{"slug":"todo-list","name":"Todo list"}}`; string(removed.Data) != want {
		t.Errorf("removeApp = %s %v, want %s", removed.Data, removed.Errors, want)
	}
	if want := `{"apps":[]}`; string(listed.Data) != want {
		t.Errorf("apps = %s, want %s", listed.Data, want)
	}
	if len(again.Errors) != 1 || again.Errors[0].Message != core.ErrNotFound.Error() {
		t.Errorf("removeApp again: errors = %+v, want %q", again.Errors, core.ErrNotFound)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error)       { return 0, errors.New("disk on fire") }
func (failingReader) Seek(int64, int) (int64, error) { return 0, nil }

func TestDeployAppReportsAnUnreadableUpload(t *testing.T) {
	r := &mutationResolver{&Resolver{service: newService(t)}}

	_, err := r.DeployApp(t.Context(), graphql.Upload{File: failingReader{}}, nil)

	if err == nil || !strings.Contains(err.Error(), "disk on fire") {
		t.Errorf("DeployApp() error = %v, want the read error", err)
	}
}

var _ io.ReadSeeker = failingReader{}

func TestMe(t *testing.T) {
	service := newService(t)
	h := NewHandler(service)
	ask := func(c core.Caller) string {
		t.Helper()
		resp := doAs(t, h, query(`{ me { login name admin } }`), c)
		if len(resp.Errors) > 0 {
			t.Fatalf("errors = %+v", resp.Errors)
		}
		return string(resp.Data)
	}
	gman := core.Person{Login: "gman@example.com", Name: "Gman"}

	// Before the store has joined, the laptop's caller has no login.
	if got, want := ask(core.Caller{Loopback: true}), `{"me":{"login":null,"name":"the laptop's owner","admin":true}}`; got != want {
		t.Errorf("on the laptop before the join: %s, want %s", got, want)
	}
	if err := service.Joined(t.Context(), gman); err != nil {
		t.Fatal(err)
	}
	if got, want := ask(core.Caller{Loopback: true}), `{"me":{"login":"gman@example.com","name":"Gman","admin":true}}`; got != want {
		t.Errorf("on the laptop: %s, want %s", got, want)
	}
	if got, want := ask(core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}}),
		`{"me":{"login":"sam@example.com","name":"Sam","admin":false}}`; got != want {
		t.Errorf("Sam: %s, want %s", got, want)
	}
}

func TestMeTellsACallerItCantTellNothing(t *testing.T) {
	h := NewHandler(newService(t))

	resp := doAs(t, h, query(`{ me { name admin } }`), core.Caller{})

	if string(resp.Data) != "null" || len(resp.Errors) != 1 || resp.Errors[0].Message != "the store can't tell who you are" {
		t.Errorf("me = %s %+v, want only the error", resp.Data, resp.Errors)
	}
}

func TestAppsShowTheirOwner(t *testing.T) {
	service := newService(t)
	h := NewHandler(service)
	// Added on the laptop before the store joined: no owner yet.
	do(t, h, upload(t, "<title>Todo list</title>"))
	if resp := do(t, h, query(`{ apps { owner { name } } }`)); string(resp.Data) != `{"apps":[{"owner":null}]}` {
		t.Errorf("apps before the join = %s %+v, want no owner", resp.Data, resp.Errors)
	}

	if err := service.Joined(t.Context(), core.Person{Login: "gman@example.com", Name: "Gman"}); err != nil {
		t.Fatal(err)
	}
	doAs(t, h, upload(t, "<title>Chores</title>"), core.Caller{Person: core.Person{Login: "sam@example.com", Name: "Sam"}})

	resp := do(t, h, query(`{ apps { name owner { login name } } }`))
	want := `{"apps":[{"name":"Todo list","owner":{"login":"gman@example.com","name":"Gman"}},` +
		`{"name":"Chores","owner":{"login":"sam@example.com","name":"Sam"}}]}`
	if string(resp.Data) != want {
		t.Errorf("apps = %s %+v, want %s", resp.Data, resp.Errors, want)
	}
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
	if err := service.Joined(t.Context(), gman.Person); err != nil {
		t.Fatal(err)
	}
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
		if string(resp.Data) != "null" || len(resp.Errors) != 1 || resp.Errors[0].Message != want {
			t.Errorf("%s by Kim = %s %+v, want only the error %q", name, resp.Data, resp.Errors, want)
		}
	}
	// The admin updates it, and it stays Sam's.
	do(t, h, uploadTo(t, "<title>Chores</title>", &slug))
	if resp := do(t, h, query(`{ apps { name owner { name } } }`)); string(resp.Data) != `{"apps":[{"name":"Chores","owner":{"name":"Sam"}}]}` {
		t.Errorf("apps = %s %+v, want Chores, Sam's", resp.Data, resp.Errors)
	}
}

func TestShareApp(t *testing.T) {
	h := joinedByGman(t)
	doAs(t, h, upload(t, "<title>Chores</title>"), gman)
	listed := func(c core.Caller) string {
		t.Helper()
		resp := doAs(t, h, query(`{ apps { slug sharing owner { name } } }`), c)
		if len(resp.Errors) != 0 {
			t.Fatalf("apps = %+v", resp.Errors)
		}
		return string(resp.Data)
	}

	// A new app is Just me: Sam doesn't see it.
	if got, want := listed(gman), `{"apps":[{"slug":"chores","sharing":"JUST_ME","owner":{"name":"Gman"}}]}`; got != want {
		t.Errorf("apps for Gman = %s, want %s", got, want)
	}
	if got, want := listed(sam), `{"apps":[]}`; got != want {
		t.Errorf("apps for Sam = %s, want %s", got, want)
	}

	// Shared with the family, Sam sees it, with its owner.
	shared := doAs(t, h, query(`mutation { shareApp(slug: "chores", with: FAMILY) { slug sharing } }`), gman)
	if want := `{"shareApp":{"slug":"chores","sharing":"FAMILY"}}`; string(shared.Data) != want {
		t.Errorf("shareApp = %s %+v, want %s", shared.Data, shared.Errors, want)
	}
	if got, want := listed(sam), `{"apps":[{"slug":"chores","sharing":"FAMILY","owner":{"name":"Gman"}}]}`; got != want {
		t.Errorf("apps for Sam once shared = %s, want %s", got, want)
	}

	// Sam can't take it back, nor share an app that isn't there.
	for mutation, want := range map[string]string{
		`mutation { shareApp(slug: "chores", with: JUST_ME) { slug } }`: "that app isn't yours; only its owner or the admin can change it",
		`mutation { shareApp(slug: "nope", with: JUST_ME) { slug } }`:   "no app with that slug",
	} {
		resp := doAs(t, h, query(mutation), sam)
		if string(resp.Data) != "null" || len(resp.Errors) != 1 || resp.Errors[0].Message != want {
			t.Errorf("%s by Sam = %s %+v, want only the error %q", mutation, resp.Data, resp.Errors, want)
		}
	}
	if got := listed(sam); !strings.Contains(got, `"sharing":"FAMILY"`) {
		t.Errorf("apps for Sam after the refusal = %s, want chores still shared with the family", got)
	}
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
	if err := json.Unmarshal(resp.Data, &data); err != nil || len(data.Apps) != 1 || data.Apps[0].Owner.Name != name {
		t.Errorf("apps = %s %+v (%v), want the owner named %q", resp.Data, resp.Errors, err, name)
	}
}
