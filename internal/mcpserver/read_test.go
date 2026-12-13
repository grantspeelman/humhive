package mcpserver

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disk on fire") }

// Opening or reading a regular file the test could stat rarely fails, so
// these swap how files are opened (openFile). Not parallel: openFile is
// package state.
func TestReadAppWhenOpeningOrReadingFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.html")
	if err := os.WriteFile(path, []byte("<title>x</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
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

		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: readApp = %v, want an error with %q", tt.name, err, tt.want)
		}
	}
}

// No store link is ever too long for a QR code, so withQRCode is given one
// here.
func TestWithQRCodeLeavesOutTheCodeForATooLongLink(t *testing.T) {
	result := withQRCode("Deployed", "https://"+strings.Repeat("a", 5000))

	if len(result.Content) != 1 {
		t.Errorf("withQRCode with a 5000-character link has %d blocks, want only the text", len(result.Content))
	}
}
