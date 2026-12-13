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

const (
	deployMutation = `mutation($file: Upload!) { deployApp(file: $file) { slug name link } }`
	appsQuery      = `{ apps { slug name link } }`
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

// Deploy adds a new app from its HTML file, with the GraphQL multipart
// request spec (https://github.com/jaydenseric/graphql-multipart-request-spec).
func (c *Client) Deploy(ctx context.Context, html []byte) (mcpserver.App, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	// Writes to a bytes.Buffer don't fail.
	form.WriteField("operations", encode(request{Query: deployMutation, Variables: map[string]any{"file": nil}}))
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
		return mcpserver.App{}, err
	}
	// The link is null until the store has joined the tailnet, so only the
	// slug is checked.
	if data.DeployApp.Slug == "" {
		return mcpserver.App{}, fmt.Errorf("the Humhive store at %s answered without the app's slug: is it the same version?", c.url)
	}
	return data.DeployApp, nil
}

// Apps lists every app, oldest first.
func (c *Client) Apps(ctx context.Context) ([]mcpserver.App, error) {
	var data struct {
		Apps []mcpserver.App `json:"apps"`
	}
	err := c.do(ctx, "application/json", strings.NewReader(encode(request{Query: appsQuery})), &data)
	return data.Apps, err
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
		messages := make([]string, len(answer.Errors))
		for i, e := range answer.Errors {
			messages[i] = e.Message
		}
		return fmt.Errorf("the Humhive store said: %s", strings.Join(messages, "; "))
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
