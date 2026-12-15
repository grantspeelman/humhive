//go:build !e2e

package main

import (
	"os/exec"
	"strings"
	"testing"
)

// A released humhive (built without -tags e2e) mustn't contain the fakes
// or httptest, which the e2e build uses for its local tailnet (D29), so it
// can't be pointed at them.
func TestTheReleaseBuildHasNoTestCode(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "net/http/httptest" || strings.HasSuffix(dep, "/internal/fake") {
			t.Errorf("humhive depends on %s, which only the e2e build may use", dep)
		}
	}
	if !strings.Contains(string(out), "/internal/cli") {
		t.Errorf("go list -deps listed %q, want humhive's packages", out)
	}
}
