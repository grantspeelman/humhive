package storepage

import (
	"io/fs"
	"testing"
)

func TestFilesAreTheBuildDirectory(t *testing.T) {
	body, err := fs.ReadFile(Files(), "placeholder.txt")
	if err != nil {
		t.Fatalf("the placeholder isn't at the build's root: %v", err)
	}
	if len(body) == 0 {
		t.Error("the placeholder is empty")
	}
}
