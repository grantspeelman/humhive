package storepage

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilesAreTheBuildDirectory(t *testing.T) {
	body, err := fs.ReadFile(Files(), Placeholder)
	require.NoError(t, err, "the placeholder isn't at the build's root")
	assert.NotEmpty(t, body, "the placeholder")
}
