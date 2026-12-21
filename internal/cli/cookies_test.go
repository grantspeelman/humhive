package cli

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/storetest"
	"github.com/grantspeelman/humhive/internal/web"
)

func TestTheLoopbackServerTakesAFullCookieJar(t *testing.T) {
	assert.Equal(t, web.MaxHeaderBytes, loopbackServer(http.NotFoundHandler(), io.Discard).MaxHeaderBytes)
}

// Over the loopback listener, a request carrying a browser's full cookie
// jar gets through to the handler.
func TestRunServesARequestWithAFullCookieJar(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan int, 1)
	cookieSize := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "a Cookie header of %d bytes", len(r.Header.Get("Cookie")))
	})
	go func() { done <- run(ctx, ln, cookieSize, nil, fake.NewTailnet(""), nil, io.Discard) }()
	jar := storetest.FullCookieJar()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
	require.NoError(t, err)
	r.Header.Set("Cookie", jar)

	resp, err := http.DefaultClient.Do(r)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, fmt.Sprintf("a Cookie header of %d bytes", len(jar)), string(body))
	cancel()
	select {
	case code := <-done:
		assert.Equal(t, 0, code, "run's exit code after cancel")
	case <-time.After(10 * time.Second):
		require.FailNow(t, "run didn't stop when cancelled")
	}
}
