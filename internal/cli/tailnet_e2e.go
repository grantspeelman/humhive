//go:build e2e

package cli

import (
	"io"
	"os"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/web"
)

// The end-to-end test build (`go build -tags e2e`, D29) puts the store on a
// local fake tailnet instead of the real one: it serves over HTTPS on
// 127.0.0.1, and the apps' links lead there, so Playwright can open them
// without Tailscale. With HUMHIVE_E2E_LOGIN=1 (fake.LoginEnv) it first waits
// for a login on a fake login page (D40). Its servers take request headers
// as big as the real node's (web.MaxHeaderBytes). A humhive built without the tag
// has none of this.
//
// It's an init that swaps newTailnet, rather than a second definition of
// it behind a !e2e tag, because gobco (rake go:cover) reads every file in a
// package whatever its build tags, and two definitions wouldn't compile.
func init() {
	newTailnet = func(_ string, out io.Writer) tailnetNode {
		t := fake.NewLocalTailnet(out, os.Getenv)
		t.MaxHeaderBytes = web.MaxHeaderBytes
		return t
	}
}
