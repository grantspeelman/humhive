package main

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMainExitsWithRunsCode(t *testing.T) {
	args, oldExit := os.Args, exit
	t.Cleanup(func() { os.Args, exit = args, oldExit })
	code := -1
	exit = func(c int) { code = c }
	os.Args = []string{"humhive", "help"}

	main()

	assert.Equal(t, 0, code, "humhive help's exit code")
}
