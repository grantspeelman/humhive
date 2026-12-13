package main

import (
	"os"
	"testing"
)

func TestMainExitsWithRunsCode(t *testing.T) {
	args, oldExit := os.Args, exit
	t.Cleanup(func() { os.Args, exit = args, oldExit })
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"humhive", "help"}

	main()

	if code != 0 {
		t.Errorf("humhive help exited %d, want 0", code)
	}
}
