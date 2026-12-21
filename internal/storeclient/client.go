// Package storeclient is the real adapter for mcpserver.Store: a client of
// the running store's GraphQL API (`humhive serve`), the same contract every
// other client uses. Every request carries the X-Humhive: 1 header the API
// asks for, and names the store by the host in its URL (localhost or
// 127.0.0.1 by default), which the store's Host check accepts.
package storeclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/grantspeelman/humhive/internal/mcpserver"
)

// Timeout caps each call to the store, answer included.
const Timeout = 30 * time.Second

// header is the custom header the API needs on every request, set to "1"
// (internal/web checks it).
const header = "X-Humhive"

// maxAnswer caps how much of an answer is read.
const maxAnswer = 4 << 20

// The messages schema.graphql documents for a slug no app has, and for an
// app that belongs to someone else, which the client turns into the
// mcpserver errors for them.
const (
	noAppToUpdate = "no app with that slug; omit slug to create one"
	noSuchApp     = "no app with that slug"
	notYours      = "that app isn't yours; only its owner or the admin can change it"
)

const (
	deployMutation = `mutation($file: Upload!, $slug: String) { deployApp(file: $file, slug: $slug) { slug name link } }`
	appsQuery      = `{ apps { slug name link } }`
	removeMutation = `mutation($slug: String!) { removeApp(slug: $slug) { slug name link } }`
	domainQuery    = `{ tailnet { domain } }`
)

// Client talks to the store at one URL.
type Client struct {
	// url is the store's address, like http://127.0.0.1:4747, for messages.
	url string
	// endpoint is its GraphQL endpoint.
	endpoint string
	http     *http.Client
}

var _ mcpserver.Store = (*Client)(nil)

// New returns a client of the store at storeURL, an http or https URL like
// http://127.0.0.1:4747, with no query or fragment.
func New(storeURL string) (*Client, error) {
	u, err := url.Parse(storeURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("the store's URL %q isn't an http:// or https:// URL with no query or fragment, like http://127.0.0.1:4747", storeURL)
	}
	return &Client{
		url:      strings.TrimSuffix(storeURL, "/"),
		endpoint: u.JoinPath("graphql").String(),
		http:     &http.Client{Timeout: Timeout},
	}, nil
}

// Deploy adds a new app from its HTML file, or updates the app with the
// slug ("" for a new app), with the GraphQL multipart request spec
// (https://github.com/jaydenseric/graphql-multipart-request-spec).
func (c *Client) Deploy(ctx context.Context, html []byte, slug string) (mcpserver.App, error) {
	// A null slug makes a new app.
	var slugVar any
	if slug != "" {
		slugVar = slug
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	// Writes to a bytes.Buffer don't fail.
	form.WriteField("operations", encode(request{Query: deployMutation, Variables: map[string]any{"file": nil, "slug": slugVar}}))
	form.WriteField("map", encode(map[string][]string{"0": {"variables.file"}}))
	part := textproto.MIMEHeader{}
	part.Set("Content-Disposition", `form-data; name="0"; filename="app.html"`)
	part.Set("Content-Type", "text/html; charset=utf-8")
	w, _ := form.CreatePart(part)
	w.Write(html)
	form.Close()

	var data struct {
		DeployApp mcpserver.App `json:"deployApp"`
	}
	if err := c.do(ctx, form.FormDataContentType(), &body, &data); err != nil {
		return mcpserver.App{}, known(err, noAppToUpdate, mcpserver.ErrNoAppToUpdate)
	}
	return c.checked(data.DeployApp)
}

// Remove removes the app with the slug, and returns it as it was.
func (c *Client) Remove(ctx context.Context, slug string) (mcpserver.App, error) {
	var data struct {
		RemoveApp mcpserver.App `json:"removeApp"`
	}
	body := encode(request{Query: removeMutation, Variables: map[string]any{"slug": slug}})
	if err := c.do(ctx, "application/json", strings.NewReader(body), &data); err != nil {
		return mcpserver.App{}, known(err, noSuchApp, mcpserver.ErrNoSuchApp)
	}
	return c.checked(data.RemoveApp)
}

// checked returns the app a mutation answered with, or an error if it has
// no slug. The link is null until the store has joined the tailnet, so only
// the slug is checked.
func (c *Client) checked(app mcpserver.App) (mcpserver.App, error) {
	if app.Slug == "" {
		return mcpserver.App{}, fmt.Errorf("the Humhive store at %s answered without the app's slug: is it the same version?", c.url)
	}
	return app, nil
}

// Apps lists the apps the caller may open, oldest first. The client calls
// as whoever is on the store's laptop, who is the admin, so that's every
// app.
func (c *Client) Apps(ctx context.Context) ([]mcpserver.App, error) {
	var data struct {
		Apps []mcpserver.App `json:"apps"`
	}
	err := c.do(ctx, "application/json", strings.NewReader(encode(request{Query: appsQuery})), &data)
	return data.Apps, err
}

// Domain returns the store's name on the tailnet, like
// humhive.tail1234.ts.net, or "" until the store has joined it (the API's
// null).
func (c *Client) Domain(ctx context.Context) (string, error) {
	var data struct {
		Tailnet struct {
			// A null domain leaves it "".
			Domain string `json:"domain"`
		} `json:"tailnet"`
	}
	err := c.do(ctx, "application/json", strings.NewReader(encode(request{Query: domainQuery})), &data)
	return data.Tailnet.Domain, err
}

// do sends one GraphQL request and decodes the answer's data into data.
func (c *Client) do(ctx context.Context, contentType string, body io.Reader, data any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, body)
	if err != nil {
		return fmt.Errorf("can't call the Humhive store at %s: %v", c.url, err)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(header, "1")
	resp, err := c.http.Do(req)
	if err != nil {
		return c.callFailed(ctx, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("the Humhive store at %s didn't answer in full: %v", c.url, err)
	}

	var answer struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(raw, &answer) != nil || (resp.StatusCode != http.StatusOK && len(answer.Errors) == 0) {
		return fmt.Errorf("the Humhive store at %s answered %s: %s", c.url, resp.Status, strings.TrimSpace(string(raw)))
	}
	if len(answer.Errors) > 0 {
		said := make(storeSaid, len(answer.Errors))
		for i, e := range answer.Errors {
			said[i] = e.Message
		}
		return said
	}
	if err := json.Unmarshal(answer.Data, data); err != nil {
		return fmt.Errorf("the Humhive store at %s answered with data this humhive doesn't understand (%v): is it the same version?", c.url, err)
	}
	return nil
}

// callFailed explains a call that got no answer.
func (c *Client) callFailed(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		// The call was cancelled: nothing for the assistant to fix.
		return ctx.Err()
	}
	if netErr := net.Error(nil); errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("the Humhive store at %s didn't answer in time (%v): ask the user to check that `humhive serve` "+
			"is working (restart it if not), then try again", c.url, c.http.Timeout)
	}
	return fmt.Errorf("the Humhive store isn't running at %s (%v): ask the user to start it with `humhive serve`, then try again", c.url, err)
}

// storeSaid is an answer with errors: the store's messages, which say what
// to do next.
type storeSaid []string

func (e storeSaid) Error() string {
	return "the Humhive store said: " + strings.Join(e, "; ")
}

// known turns the store's answer err into the mcpserver error the
// assistant is told what to do about: notFound when the store said only
// missing (its message for a slug no app has), and mcpserver.ErrNotYours
// when it said only that the app is someone else's. Any other err is
// returned as it is.
func known(err error, missing string, notFound error) error {
	switch {
	case saidOnly(err, missing):
		return fmt.Errorf("the Humhive store said: %w", notFound)
	case saidOnly(err, notYours):
		return fmt.Errorf("the Humhive store said: %w", mcpserver.ErrNotYours)
	}
	return err
}

// saidOnly tells whether err is the store answering with message alone.
func saidOnly(err error, message string) bool {
	var said storeSaid
	return errors.As(err, &said) && len(said) == 1 && said[0] == message
}

// request is a GraphQL request body.
type request struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

// encode returns v as JSON. It's only given values that always encode.
func encode(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
