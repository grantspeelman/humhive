package mcpserver

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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

// No store link is ever too long for a QR code, so deployReply is given one
// here: the message for the user leaves the QR code out, and so does the
// note.
func TestDeployReplyLeavesOutTheQRCodeForATooLongLink(t *testing.T) {
	link := "https://h.ts.net/" + strings.Repeat("a", 5000)

	result := deployReply(App{Slug: "a", Name: "A", Link: link}, false)

	if len(result.Content) != 2 {
		t.Fatalf("deployReply with a 5000-character link has %d blocks, want a note and a message", len(result.Content))
	}
	note := result.Content[0].(*mcp.TextContent).Text
	msg := result.Content[1].(*mcp.TextContent).Text
	if strings.Contains(note, "QR") || !strings.HasSuffix(note, "Copy it whole, from its first line to its last.") {
		t.Errorf("deployReply's note = %q, want no mention of a QR code", note)
	}
	if want := "\"A\" is on Humhive. Open it on your laptop or phone: " + link + "\n\n" +
		"The store page lists every app with a QR code to scan: https://h.ts.net/\n"; msg != want {
		t.Errorf("deployReply's message = %q, want %q: the link and store page, no QR code", msg, want)
	}
}
