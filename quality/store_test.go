package quality

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cucumber/godog"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	_ "modernc.org/sqlite"
)

// server is a running `humhive serve` of the end-to-end test build: on its
// loopback listener, like http://localhost:41234, and on the local fake
// tailnet, like https://127.0.0.1:41235, where every caller is its owner,
// the admin (internal/fake.LocalTailnet).
type server struct {
	loopback string
	tailnet  string
}

// output is a command's combined output, safe to read while it runs.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// The lines `humhive serve` prints as it starts: its loopback listener's
// address, then, once it has joined the local tailnet, the store page's.
var (
	servingLine = regexp.MustCompile(`serving on (http://localhost:\d+)`)
	joinedLine  = regexp.MustCompile(`the store page is at (https://127\.0\.0\.1:\d+)/`)
)

// client talks to the store as a browser on the laptop would: never through
// a proxy, trusting the local tailnet's self-signed certificate, and without
// following redirects, so each answer is the store's own.
var client = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		Proxy:           nil,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// serveEnv is the environment a humhive process gets: its own home, and
// nothing from the suite's (no proxies, no XDG directories).
func serveEnv(home string, extra ...string) []string {
	return append([]string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}, extra...)
}

// startStore runs `humhive serve` of the end-to-end test build on a free
// loopback port, with dataHome as its XDG_DATA_HOME ("" for a new one),
// until the scenario ends, and waits until it has joined the local tailnet.
func (w *world) startStore(dataHome string) error {
	bin, err := e2e.binary()
	if err != nil {
		return err
	}
	home, err := w.temp("home")
	if err != nil {
		return err
	}
	if dataHome == "" {
		dataHome = filepath.Join(home, "data")
	}
	cmd := exec.Command(bin, "serve", "--listen", "127.0.0.1:0")
	cmd.Env = serveEnv(home, "XDG_DATA_HOME="+dataHome, "XDG_STATE_HOME="+filepath.Join(home, "state"))
	out := &output{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	go func() { cmd.Wait(); close(exited) }()
	w.cleanups = append(w.cleanups, func() {
		cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
			<-exited
		}
	})
	deadline := time.After(30 * time.Second)
	for {
		text := out.String()
		serving, joined := servingLine.FindStringSubmatch(text), joinedLine.FindStringSubmatch(text)
		if serving != nil && joined != nil {
			w.store = &server{loopback: serving[1], tailnet: joined[1]}
			return nil
		}
		select {
		case <-exited:
			return fmt.Errorf("humhive serve stopped before it had joined the local tailnet:\n%s", text)
		case <-deadline:
			return fmt.Errorf("humhive serve hadn't joined the local tailnet after 30s:\n%s", text)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// answer is what the store answered to one request.
type answer struct {
	// asked says what was asked, for failures.
	asked  string
	status int
	header http.Header
	body   string
}

func (a answer) String() string {
	return fmt.Sprintf("%s: %d %s", a.asked, a.status, strings.TrimSpace(a.body))
}

// ask sends r and returns the answer.
func ask(r *http.Request) (answer, error) {
	asked := r.Method + " " + r.URL.String()
	if r.Host != "" && r.Host != r.URL.Host {
		asked += " (Host: " + r.Host + ")"
	}
	resp, err := client.Do(r)
	if err != nil {
		return answer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return answer{}, err
	}
	return answer{asked: asked, status: resp.StatusCode, header: resp.Header, body: string(body)}, nil
}

// askAll sends each request, keeping the answers for the Then steps.
func (w *world) askAll(requests ...*http.Request) error {
	w.answers = nil
	for _, r := range requests {
		a, err := ask(r)
		if err != nil {
			return err
		}
		w.answers = append(w.answers, a)
	}
	return nil
}

// fromAnotherSite marks r as a browser marks a request a page on another
// site makes.
func fromAnotherSite(r *http.Request) *http.Request {
	r.Header.Set("Origin", "https://elsewhere.example")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	return r
}

// app is an app as the API lists it.
type app struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Link string `json:"link"`
}

// graphQL sends a request to the store's API on the loopback listener, as
// `humhive mcp` does, and decodes its data into data, failing on an error.
func (w *world) graphQL(body io.Reader, contentType string, data any) error {
	r, err := http.NewRequest(http.MethodPost, w.store.loopback+"/graphql", body)
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("X-Humhive", "1")
	a, err := ask(r)
	if err != nil {
		return err
	}
	var reply apiReply
	if err := json.Unmarshal([]byte(a.body), &reply); err != nil {
		return fmt.Errorf("the API answered %v", a)
	}
	if len(reply.Errors) > 0 {
		return fmt.Errorf("the API said: %s", reply.Errors[0].Message)
	}
	return json.Unmarshal(reply.Data, data)
}

// apiReply is a GraphQL answer, its data left undecoded.
type apiReply struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// listed is the apps the store lists for its admin.
func (w *world) listed() ([]app, error) {
	var data struct {
		Apps []app `json:"apps"`
	}
	err := w.graphQL(strings.NewReader(`{"query":"{ apps { slug name link } }"}`), "application/json", &data)
	return data.Apps, err
}

// uploadRequest is a request to add the app page to the store, as the API's
// multipart upload, to address.
func uploadRequest(address string, page []byte) (*http.Request, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("operations", `{"query":"mutation($file: Upload!) { deployApp(file: $file) { slug name link } }","variables":{"file":null}}`)
	mw.WriteField("map", `{"0":["variables.file"]}`)
	part, err := mw.CreateFormFile("0", "app.html")
	if err != nil {
		return nil, err
	}
	part.Write(page)
	mw.Close()
	r, err := http.NewRequest(http.MethodPost, address+"/graphql", &body)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r, nil
}

// page is an app titled title, with an inline script, which the store moves
// into a file of its own as it serves the page.
func page(title string) []byte {
	return fmt.Appendf(nil, "<!doctype html><html><head><title>%s</title></head>"+
		"<body><h1>%s</h1><script>document.body.dataset.ready = \"yes\";</script></body></html>", title, title)
}

// addApp adds the app page through the API, as `humhive mcp` does.
func (w *world) addApp(title string, page []byte) error {
	r, err := uploadRequest(w.store.loopback, page)
	if err != nil {
		return err
	}
	r.Header.Set("X-Humhive", "1")
	a, err := ask(r)
	if err != nil {
		return err
	}
	var reply struct {
		Data struct {
			DeployApp app `json:"deployApp"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(a.body), &reply); err != nil || len(reply.Errors) > 0 || reply.Data.DeployApp.Link == "" {
		return fmt.Errorf("adding %q: the store answered %v", title, a)
	}
	w.apps[title] = reply.Data.DeployApp
	return nil
}

// appLink is the address of the app the scenario added as title.
func (w *world) appLink(title string) (string, error) {
	a, ok := w.apps[title]
	if !ok {
		return "", fmt.Errorf("no app titled %q was added", title)
	}
	return strings.TrimSuffix(a.Link, "/"), nil
}

// inlineScript is the address of the first script the store moved out of a
// page it served, by its src.
var inlineScript = regexp.MustCompile(`<script src="(__inline/[0-9a-f]{64}\.js)"`)

// appFiles are requests for every kind of file the app's address serves:
// its page, the inline script moved out of it, its manifest, its icons,
// and a file it doesn't have.
func (w *world) appFiles(title string) ([]*http.Request, error) {
	link, err := w.appLink(title)
	if err != nil {
		return nil, err
	}
	served, err := ask(mustGet(link + "/"))
	if err != nil {
		return nil, err
	}
	script := inlineScript.FindStringSubmatch(served.body)
	if script == nil {
		return nil, fmt.Errorf("%q's page has no script moved into a file: %v", title, served)
	}
	var requests []*http.Request
	for _, path := range []string{"/", "/" + script[1], "/manifest.webmanifest", "/icon-192.png", "/icon-512.png", "/no-such-file"} {
		requests = append(requests, mustGet(link+path))
	}
	return requests, nil
}

func mustGet(address string) *http.Request {
	r, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		panic(err)
	}
	return r
}

// storeAndApp are requests for the store page, its API (who I am, my apps
// and its tailnet) and an old link to the app, at each of the store's
// addresses, and for every kind of file the app titled title serves.
func (w *world) storeAndApp(title string) ([]*http.Request, error) {
	requests, err := w.appFiles(title)
	if err != nil {
		return nil, err
	}
	for _, address := range []string{w.store.loopback, w.store.tailnet} {
		api, _ := http.NewRequest(http.MethodPost, address+"/graphql", strings.NewReader(`{"query":"{ me { login } apps { slug } tailnet { loginLink domain } }"}`))
		api.Header.Set("Content-Type", "application/json")
		api.Header.Set("X-Humhive", "1")
		requests = append(requests, mustGet(address+"/"), api, mustGet(address+"/apps/"+w.apps[title].Slug+"/"))
	}
	return requests, nil
}

// fullJar is the Cookie header of a browser's cookie jar holding count
// cookies, each with a name and value of size bytes, the most a browser
// keeps per cookie (Chromium's is 4 KiB). The first is a session cookie
// naming someone else, as an app could plant one.
func fullJar(count, size int) string {
	cookies := make([]string, count)
	for i := range cookies {
		name := fmt.Sprintf("c%03d", i)
		if i == 0 {
			name = "session"
		}
		value := strings.Repeat("x", size-len(name)-1)
		if i == 0 {
			value = "sam@example.com" + value[len("sam@example.com"):]
		}
		cookies[i] = name + "=" + value
	}
	return strings.Join(cookies, "; ")
}

// cspDirectives is a Content-Security-Policy's directives, each with its
// sources.
func cspDirectives(policy string) map[string][]string {
	directives := map[string][]string{}
	for _, d := range strings.Split(policy, ";") {
		fields := strings.Fields(d)
		if len(fields) > 0 {
			directives[strings.ToLower(fields[0])] = fields[1:]
		}
	}
	return directives
}

// ownAddressOnly checks a page's Content-Security-Policy lets it load from
// and send to its own address ('self') and nowhere else: every directive's
// sources are 'self', 'none', or, for images, data: and blob: (which are
// made in the page, not fetched), with inline styles allowed; scripts only
// from its own address, with no inline or eval'd code; and no workers,
// frames, plugins, form posts or <base>, nor framing by anyone.
func ownAddressOnly(policy string) error {
	directives := cspDirectives(policy)
	allowed := map[string][]string{"img-src": {"data:", "blob:"}, "style-src": {"'unsafe-inline'"}}
	for name, sources := range directives {
		for _, source := range sources {
			if source != "'self'" && source != "'none'" && !slices.Contains(allowed[name], source) {
				return fmt.Errorf("its %s allows %s, beyond its own address: %q", name, source, policy)
			}
		}
	}
	for name, want := range map[string]string{
		"default-src": "'none'", "script-src": "'self'", "connect-src": "'self'", "worker-src": "'none'",
		"frame-src": "'none'", "object-src": "'none'", "form-action": "'none'", "base-uri": "'none'",
		"frame-ancestors": "'none'",
	} {
		if got := directives[name]; !slices.Equal(got, []string{want}) {
			return fmt.Errorf("its %s is %q, want %s: %q", name, strings.Join(got, " "), want, policy)
		}
	}
	return nil
}

func (w *world) storeSteps(sc *godog.ScenarioContext) {
	sc.Given(`^the store is running$`, func() error { return w.startStore("") })
	sc.Given(`^I have added an app titled "([^"]*)"$`, func(title string) error { return w.addApp(title, page(title)) })

	sc.When(`^a page on another site reaches the store under that site's name$`, func() error {
		var requests []*http.Request
		for _, address := range []string{w.store.loopback, w.store.tailnet} {
			r := fromAnotherSite(mustGet(address + "/"))
			u, _ := url.Parse(address)
			r.Host = "elsewhere.example:" + u.Port()
			requests = append(requests, r)
		}
		return w.askAll(requests...)
	})
	sc.When(`^a page on another site asks the store's API for my apps$`, func() error {
		var requests []*http.Request
		for _, address := range []string{w.store.loopback, w.store.tailnet} {
			for _, header := range []string{"", "0"} {
				r, _ := http.NewRequest(http.MethodPost, address+"/graphql", strings.NewReader(`{"query":"{ apps { slug } }"}`))
				r.Header.Set("Content-Type", "application/json")
				if header != "" {
					r.Header.Set("X-Humhive", header)
				}
				requests = append(requests, fromAnotherSite(r))
			}
		}
		return w.askAll(requests...)
	})
	sc.When(`^a page on another site uploads an app titled "([^"]*)" to the store$`, func(title string) error {
		var requests []*http.Request
		for _, address := range []string{w.store.loopback, w.store.tailnet} {
			r, err := uploadRequest(address, page(title))
			if err != nil {
				return err
			}
			requests = append(requests, fromAnotherSite(r))
		}
		return w.askAll(requests...)
	})
	sc.When(`^I try to manage the store from "([^"]*)"'s own address$`, func(title string) error {
		link, err := w.appLink(title)
		if err != nil {
			return err
		}
		post, _ := http.NewRequest(http.MethodPost, link+"/graphql", strings.NewReader(`{"query":"{ apps { slug } }"}`))
		post.Header.Set("Content-Type", "application/json")
		post.Header.Set("X-Humhive", "1")
		return w.askAll(post,
			mustGet(link+"/graphql?query=%7B%20apps%20%7B%20slug%20%7D%20%7D"),
			mustGet(link+"/index.html"),
			mustGet(link+"/flutter_bootstrap.js"),
			mustGet(link+"/main.dart.js"))
	})
	// The suite doesn't build the store page (that needs Flutter), so the
	// store answers / with its "built without its store page" 404, which
	// carries the store page's headers as its every answer does
	// (internal/web's servePage).
	sc.When(`^another site's page puts the store page in a frame$`, func() error {
		var requests []*http.Request
		for _, address := range []string{w.store.loopback, w.store.tailnet} {
			r := fromAnotherSite(mustGet(address + "/"))
			r.Header.Set("Sec-Fetch-Dest", "iframe")
			requests = append(requests, r)
		}
		return w.askAll(requests...)
	})
	sc.When(`^another site's page puts any of "([^"]*)"'s files in a frame$`, func(title string) error {
		requests, err := w.appFiles(title)
		if err != nil {
			return err
		}
		for _, r := range requests {
			fromAnotherSite(r).Header.Set("Sec-Fetch-Dest", "iframe")
		}
		return w.askAll(requests...)
	})
	sc.When(`^the browser loads each of "([^"]*)"'s files$`, func(title string) error {
		requests, err := w.appFiles(title)
		if err != nil {
			return err
		}
		return w.askAll(requests...)
	})
	sc.When(`^"([^"]*)" is opened$`, func(title string) error {
		link, err := w.appLink(title)
		if err != nil {
			return err
		}
		return w.askAll(mustGet(link + "/"))
	})
	sc.When(`^I add an app titled "([^"]*)" of (\d+) MiB and one byte$`, func(title string, mib int) error {
		r, err := uploadRequest(w.store.loopback, sized(title, mib<<20+1))
		if err != nil {
			return err
		}
		r.Header.Set("X-Humhive", "1")
		return w.askAll(r)
	})
	sc.When(`^the assistant deploys an app titled "([^"]*)" of (\d+) MiB and one byte with humhive mcp$`, w.deployWithMCP)

	sc.Then(`^the store answers it with (\d{3}) ([A-Za-z ]+)$`, w.everyAnswerIs)
	sc.Then(`^the store answers it with (\d{3}) ([A-Za-z ]+), saying it needs the header "([^"]*)"$`,
		func(status int, text, header string) error {
			if err := w.everyAnswerIs(status, text); err != nil {
				return err
			}
			return w.everyAnswer(func(a answer) error {
				if !strings.Contains(a.body, header) {
					return errors.New("it doesn't name the header " + header)
				}
				return nil
			})
		})
	sc.Then(`^"([^"]*)" isn't in my apps$`, func(title string) error {
		apps, err := w.listed()
		if err != nil {
			return err
		}
		for _, a := range apps {
			if a.Name == title {
				return fmt.Errorf("%q is in my apps: %v", title, apps)
			}
		}
		return nil
	})
	sc.Then(`^the store's API and the store page's files aren't found there, with (\d{3}) ([A-Za-z ]+)$`, w.everyAnswerIs)
	sc.Then(`^every answer carries "([^"]*): ([^"]*)"$`, func(name, value string) error {
		return w.everyAnswer(func(a answer) error {
			if got := a.header.Values(name); !slices.Equal(got, []string{value}) {
				return fmt.Errorf("its %s is %q, want %q", name, got, value)
			}
			return nil
		})
	})
	sc.Then(`^every answer's Content-Security-Policy has "([^"]*)"$`, func(directive string) error {
		fields := strings.Fields(directive)
		return w.everyAnswer(func(a answer) error {
			policies := a.header.Values("Content-Security-Policy")
			for _, policy := range policies {
				if slices.Equal(cspDirectives(policy)[fields[0]], fields[1:]) {
					return nil
				}
			}
			return fmt.Errorf("its Content-Security-Policy %q hasn't %q", policies, directive)
		})
	})
	sc.Then(`^every answer names its content type$`, func() error {
		return w.everyAnswer(func(a answer) error {
			if len(a.header.Values("Content-Type")) != 1 || a.header.Get("Content-Type") == "" {
				return fmt.Errorf("its Content-Type is %q", a.header.Values("Content-Type"))
			}
			return nil
		})
	})
	sc.Then(`^its page's Content-Security-Policy lets it load from and send to only its own address$`, func() error {
		return w.everyAnswer(func(a answer) error {
			if a.status != http.StatusOK {
				return errors.New("it isn't the app's page")
			}
			policies := a.header.Values("Content-Security-Policy")
			if len(policies) != 1 {
				return fmt.Errorf("it has %d Content-Security-Policy headers, want 1", len(policies))
			}
			return ownAddressOnly(policies[0])
		})
	})
	sc.Then(`^the page it's sent runs no inline script$`, func() error {
		return w.everyAnswer(func(a answer) error {
			if strings.Contains(a.body, "dataset.ready") {
				return errors.New("the page still has its inline script in it")
			}
			if !inlineScript.MatchString(a.body) {
				return errors.New("the page has no script file in place of its inline script")
			}
			return nil
		})
	})
	sc.Then(`^the store refuses it as too large$`, func() error {
		return w.everyAnswer(func(a answer) error {
			var reply apiReply
			if err := json.Unmarshal([]byte(a.body), &reply); err != nil {
				return fmt.Errorf("it isn't an API answer: %w", err)
			}
			if string(reply.Data) != "null" || len(reply.Errors) != 1 || !strings.Contains(reply.Errors[0].Message, "request body too large") {
				return errors.New(`want no data and the one error "request body too large"`)
			}
			return nil
		})
	})
	sc.When(`^I open the store page, its API and "([^"]*)" at each of their addresses$`, func(title string) error {
		requests, err := w.storeAndApp(title)
		if err != nil {
			return err
		}
		return w.askAll(requests...)
	})
	sc.Given(`^an app has filled the browser's cookie jar with (\d+) cookies of (\d+) KiB each$`, func(count, kib int) {
		w.jar = fullJar(count, kib<<10)
	})
	// What the full-jar scenario can and can't show. On the e2e build's fake
	// tailnet the caller is fixed by the fake, whatever the headers, and
	// loopback callers are the admin, so the planted session cookie can't by
	// itself prove the store reads no cookies: that rests on internal/web's
	// dropCookies unit tests. And the tailnet half runs on the fake
	// tailnet's httptest servers, not tsnet's listener, so a header limit
	// set only on the tsnet server wouldn't be caught here; the loopback
	// half runs on humhive serve's own server.
	sc.When(`^I open the store page, its API and "([^"]*)" at each of their addresses with that jar$`, func(title string) error {
		// Each request twice: as it comes with no cookies, then with the
		// jar, so the Then step can compare the two answers.
		bare, err := w.storeAndApp(title)
		if err != nil {
			return err
		}
		flooded, err := w.storeAndApp(title)
		if err != nil {
			return err
		}
		for _, r := range flooded {
			r.Header.Set("Cookie", w.jar)
		}
		if err := w.askAll(bare...); err != nil {
			return err
		}
		w.bare = w.answers
		return w.askAll(flooded...)
	})
	sc.Then(`^every answer is the one the store gives with no cookies$`, func() error {
		if len(w.bare) != len(w.answers) {
			return fmt.Errorf("asked %d requests with no cookies and %d with the jar", len(w.bare), len(w.answers))
		}
		var errs []error
		for i, a := range w.answers {
			if a.status != w.bare[i].status || a.body != w.bare[i].body {
				errs = append(errs, fmt.Errorf("with the jar, %v; with no cookies, %d %s", a, w.bare[i].status, strings.TrimSpace(w.bare[i].body)))
			}
		}
		return errors.Join(errs...)
	})
	sc.Then(`^the store still knows me as "([^"]*)" on the tailnet$`, func(login string) error {
		for _, a := range w.answers {
			if strings.HasPrefix(a.asked, "POST "+w.store.tailnet+"/graphql") {
				if !strings.Contains(a.body, `"login":"`+login+`"`) {
					return fmt.Errorf("the store took me for someone else: %v", a)
				}
				return nil
			}
		}
		return errors.New("the store's API on the tailnet wasn't asked")
	})
	sc.Then(`^no answer sets a cookie$`, func() error {
		return w.everyAnswer(func(a answer) error {
			if cookies := a.header.Values("Set-Cookie"); len(cookies) > 0 {
				return fmt.Errorf("it sets the cookies %q", cookies)
			}
			return nil
		})
	})
	sc.Then(`^humhive mcp refuses it, saying it's over the limit of (\d+) MiB$`, func(mib int) error {
		want := fmt.Sprintf("over Humhive's limit of %d MiB", mib)
		if w.run == nil || !w.run.failed || !strings.Contains(w.run.output, want) {
			return fmt.Errorf("deploy_app answered %+v, want an error saying %q", w.run, want)
		}
		return nil
	})

	sc.Given(`^a store database from before apps had owners holds the apps "([^"]*)" and "([^"]*)"$`, w.olderDatabase)
	sc.When(`^the store opens it$`, func() error { return w.startStore(w.dataHome) })
	sc.Then(`^"([^"]*)" and "([^"]*)" are listed, each opening with the page it had$`, w.keptTheirPages)
}

// everyAnswerIs checks every answer the last step got has the status, whose
// text is text.
func (w *world) everyAnswerIs(status int, text string) error {
	if http.StatusText(status) != text {
		return fmt.Errorf("%d is %q, not %q", status, http.StatusText(status), text)
	}
	return w.everyAnswer(func(a answer) error {
		if a.status != status {
			return fmt.Errorf("want %d %s", status, text)
		}
		return nil
	})
}

// everyAnswer checks each answer the last step got with check.
func (w *world) everyAnswer(check func(answer) error) error {
	if len(w.answers) == 0 {
		return errors.New("nothing was asked")
	}
	var errs []error
	for _, a := range w.answers {
		if err := check(a); err != nil {
			errs = append(errs, fmt.Errorf("%v: %w", a, err))
		}
	}
	return errors.Join(errs...)
}

// sized is an app titled title of exactly size bytes.
func sized(title string, size int) []byte {
	page := page(title)
	return append(page, bytes.Repeat([]byte(" "), size-len(page))...)
}

// finished is a command that has run: whether it failed, its exit code and
// what it printed (or, for an MCP tool, its reply), and how long it took.
type finished struct {
	failed bool
	code   int
	output string
	took   time.Duration
}

// deployWithMCP runs `humhive mcp` against the store, as Claude Code does,
// and calls its deploy_app tool with a file of mib MiB and one byte.
func (w *world) deployWithMCP(title string, mib int) error {
	bin, err := e2e.binary()
	if err != nil {
		return err
	}
	dir, err := w.temp("mcp")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "big.html")
	if err := os.WriteFile(path, sized(title, mib<<20+1), 0o600); err != nil {
		return err
	}
	cmd := exec.Command(bin, "mcp", "--store", w.store.loopback)
	cmd.Env = serveEnv(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "deploy_app", Arguments: map[string]any{"path": path}})
	if err != nil {
		return err
	}
	var text []string
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			text = append(text, t.Text)
		}
	}
	w.run = &finished{failed: res.IsError, output: strings.Join(text, "\n")}
	return nil
}

// olderDatabase writes a store database as humhive wrote it before apps had
// owners (testdata/before-owners.sql), holding two apps, each with an
// earlier version, where the store started next will find it. It's a file
// the binary reads as it starts, laid out before it runs, as Testing levels
// in docs/code-design.md allows; once the store runs, its state is reached
// only through its API.
func (w *world) olderDatabase(first, second string) error {
	home, err := w.temp("data")
	if err != nil {
		return err
	}
	w.dataHome = home
	if err := os.MkdirAll(filepath.Join(home, "humhive"), 0o700); err != nil {
		return err
	}
	schema, err := os.ReadFile(filepath.Join("..", "testdata", "before-owners.sql"))
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", filepath.Join(home, "humhive", "humhive.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.Exec(string(schema)); err != nil {
		return err
	}
	w.older = map[string]string{}
	for i, title := range []string{first, second} {
		html := fmt.Sprintf("<!doctype html><html><head><title>%s</title></head><body><h1>%s</h1><p>Kept since %d.</p></body></html>",
			title, title, 2020+i)
		w.older[title] = html
		id, slug := fmt.Sprintf("app-%d", i), strings.ToLower(strings.ReplaceAll(title, " ", "-"))
		if _, err := db.Exec("INSERT INTO apps (id, slug, name, html, created_at) VALUES (?, ?, ?, ?, ?)",
			id, slug, title, []byte(html), time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC).UnixNano()); err != nil {
			return err
		}
		if _, err := db.Exec("INSERT INTO versions (app_id, name, html, replaced_at) VALUES (?, ?, ?, ?)",
			id, title+" (old)", []byte("<title>old</title>"), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).UnixNano()); err != nil {
			return err
		}
	}
	return nil
}

// keptTheirPages checks both apps of the older database are listed and
// open at their addresses with the body of the page they had.
func (w *world) keptTheirPages(first, second string) error {
	apps, err := w.listed()
	if err != nil {
		return err
	}
	var errs []error
	for _, title := range []string{first, second} {
		i := slices.IndexFunc(apps, func(a app) bool { return a.Name == title })
		if i < 0 {
			errs = append(errs, fmt.Errorf("%q isn't listed: %v", title, apps))
			continue
		}
		a, err := ask(mustGet(apps[i].Link))
		if err != nil {
			return err
		}
		html := w.older[title]
		body := html[strings.Index(html, "<body>"):]
		if a.status != http.StatusOK || !strings.Contains(a.body, body) {
			errs = append(errs, fmt.Errorf("%q opened as %v, want its page with %q", title, a, body))
		}
	}
	return errors.Join(errs...)
}
