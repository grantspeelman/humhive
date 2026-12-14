package fake

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
)

// LocalTailnet is the tailnet of the end-to-end test build (`go build -tags
// e2e`, D29 in plans/first-workflow-skeleton.md): a fake Tailnet whose Serve
// really serves, over HTTPS on a port of 127.0.0.1 with httptest's
// self-signed certificate, and joins as that address (127.0.0.1:<port>). The
// apps' links are then https://127.0.0.1:<port>/apps/<slug>/, which a
// browser on this machine can open (ignoring the certificate), as the
// owner's phone opens the ts.net ones. The Host check accepts 127.0.0.1 with
// any port.
//
// Only the e2e build uses it (internal/cli/tailnet_e2e.go), so a released
// humhive, which doesn't import this package, can't be pointed at it. It
// isn't behind the tag itself, as gobco type-checks the e2e build's files
// against untagged packages.
type LocalTailnet struct {
	*Tailnet
	out io.Writer
}

// NewLocalTailnet returns a local tailnet that hasn't joined yet. It tells
// the owner where it serves on out, as the real one does.
func NewLocalTailnet(out io.Writer) *LocalTailnet {
	return &LocalTailnet{Tailnet: NewTailnet(""), out: out}
}

// Serve serves handler until ctx ends, then returns ctx's error.
func (t *LocalTailnet) Serve(ctx context.Context, handler http.Handler) error {
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.ErrorLog = log.New(t.out, "humhive: on the local tailnet: ", 0)
	srv.StartTLS()
	defer srv.Close()
	domain := strings.TrimPrefix(srv.URL, "https://")
	fmt.Fprintf(t.out, "humhive: on the local test tailnet; the store page is at https://%s/\n", domain)
	t.Join(domain)
	<-ctx.Done()
	return ctx.Err()
}
