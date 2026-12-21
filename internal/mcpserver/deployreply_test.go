package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// These test deployReply directly, for cases the store never gives; the
// reply's usual shape is checked through the tools in server_test.go
// (checkDeployReply).

// No store link is ever too long for a QR code: the message for the user
// leaves the QR code out, and so does the note.
func TestDeployReplyLeavesOutTheQRCodeForATooLongLink(t *testing.T) {
	link := "https://h.ts.net/" + strings.Repeat("a", 5000)

	result := deployReply(t.Context(), domainStore{domain: "h.ts.net"}, App{Slug: "a", Name: "A", Link: link}, false, "")

	if len(result.Content) != 2 {
		t.Fatalf("deployReply with a 5000-character link has %d blocks, want a note and a message", len(result.Content))
	}
	note := result.Content[0].(*mcp.TextContent).Text
	msg := result.Content[1].(*mcp.TextContent).Text
	if strings.Contains(note, "QR") || !strings.Contains(note, "Copy it whole, from its first line to its last. Paste it as Markdown") {
		t.Errorf("deployReply's note = %q, want no mention of a QR code", note)
	}
	if want := "**A** is on Humhive. Open it on your laptop or phone: " + link + "\n\n" +
		"The store page lists every app with a QR code to scan: https://h.ts.net/\n"; msg != want {
		t.Errorf("deployReply's message = %q, want %q: the link and store page, no QR code", msg, want)
	}
}

// A <title> can have quotes and Markdown characters: the message for the
// user escapes them, so the name shows as it is in the assistant's answer.
func TestDeployReplyEscapesMarkdownInTheAppsName(t *testing.T) {
	result := deployReply(t.Context(), domainStore{domain: "h.ts.net"}, App{Slug: "say-hi", Name: `Say "hi" *now* [x]_y_ ` + "`z` <b> a|b ~c~ \\", Link: "https://h.ts.net:8400/"}, true, "")

	msg := result.Content[1].(*mcp.TextContent).Text
	want := `**Say "hi" \*now\* \[x\]\_y\_ ` + "\\`z\\` \\<b\\> a\\|b \\~c\\~ \\\\** is updated, at the same link: https://h.ts.net:8400/\n"
	if !strings.HasPrefix(msg, want) {
		t.Errorf("deployReply's message = %q, want it to start %q", msg, want)
	}
}
