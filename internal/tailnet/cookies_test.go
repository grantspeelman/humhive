package tailnet

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/storetest"
	"github.com/grantspeelman/humhive/internal/web"
)

func TestTheNodesServersTakeAFullCookieJar(t *testing.T) {
	assert.Equal(t, web.MaxHeaderBytes, (&Node{out: io.Discard}).httpServer(nil, http.NotFoundHandler()).MaxHeaderBytes)
}

// A phone whose cookie jar an app has filled still gets the store and the
// apps over the tailnet, over HTTP/1.1, the only protocol the node offers
// (its TLS listener names none in ALPN), even to a client that would take
// HTTP/2.
func TestAFullCookieJarGetsThroughOnTheTailnet(t *testing.T) {
	url, _ := startControl(t, "tail-test.ts.net")
	cert, _ := selfSigned(t)
	node := &Node{server: testServer(t, url, Hostname), certs: &testCerts{cert: cert}}
	node.ServeApp(8400)
	cookieSize := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s with a Cookie header of %d bytes", r.Proto, len(r.Header.Get("Cookie")))
	})
	start(t, node, cookieSize)
	eventually(t, "the node to join", func() bool { return node.Domain() == domain })
	phone := up(t, url, "phone")
	jar := storetest.FullCookieJar()

	for port, want := range map[int]string{
		443:  fmt.Sprintf("HTTP/1.1 with a Cookie header of %d bytes", len(jar)),
		8400: "app 8400 to ",
	} {
		client := clientOf(phone, node, port)
		client.Transport.(*http.Transport).ForceAttemptHTTP2 = true
		var body string
		// The first request can race the nodes' connection to DERP.
		eventually(t, fmt.Sprintf("port %d with a full jar", port), func() bool {
			r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("https://%s:%d/", domain, port), nil)
			require.NoError(t, err)
			r.Header.Set("Cookie", jar)
			resp, err := client.Do(r)
			if err != nil {
				return false
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			body = fmt.Sprintf("%d %s", resp.StatusCode, b)
			return true
		})
		client.CloseIdleConnections()
		assert.True(t, strings.HasPrefix(body, "200 "+want), "port %d = %q, want 200 %q", port, body, want)
	}
}
