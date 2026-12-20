package mcpserver

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disk on fire") }

// Opening or reading a regular file the test could stat rarely fails, so
// these swap how files are opened (openFile). Not parallel: openFile is
// package state.
func TestReadAppWhenOpeningOrReadingFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.html")
	require.NoError(t, os.WriteFile(path, []byte("<title>x</title>"), 0o600))
	tests := []struct {
		name string
		open func(string) (io.ReadCloser, error)
		want string
	}{
		{"can't open", func(string) (io.ReadCloser, error) { return nil, errors.New("no access") },
			"can't open " + path + " (no access)"},
		{"can't read", func(string) (io.ReadCloser, error) { return io.NopCloser(failingReader{}), nil },
			"can't read " + path + " (disk on fire)"},
		{"grew too big", func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(strings.Repeat("x", MaxFileSize+1))), nil
		}, "over Humhive's limit of 8 MiB"},
	}
	old := openFile
	t.Cleanup(func() { openFile = old })
	for _, tt := range tests {
		openFile = tt.open

		_, err := readApp(path)

		assert.ErrorContains(t, err, tt.want, tt.name)

	}
}
