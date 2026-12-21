package mcpserver

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These test deployReply directly, for cases the store never gives; the
// reply's usual shape is checked through the tools in server_test.go
// (checkDeployReply).

// No store link is ever too long for a QR code: the message for the user
// leaves the QR code out, and so does the note.
func TestDeployReplyLeavesOutTheQRCodeForATooLongLink(t *testing.T) {
	link := "https://h.ts.net/" + strings.Repeat("a", 5000)

	result := deployReply(t.Context(), domainStore{domain: "h.ts.net"}, App{Slug: "a", Name: "A", Link: link}, false, "")

	require.Len(t, result.Content, 2, "want a note and a message")
	note := result.Content[0].(*mcp.TextContent).Text
	msg := result.Content[1].(*mcp.TextContent).Text
	assert.NotContains(t, note, "QR")
	assert.Contains(t, note, "Copy it whole, from its first line to its last. Paste it as Markdown")
	assert.Equal(t, "**A** is on Humhive. Open it on your laptop or phone: "+link+"\n\n"+
		"The store page lists every app with a QR code to scan: https://h.ts.net/\n", msg,
		"want the link and store page, no QR code")
}

// A <title> can have quotes and Markdown characters: the message for the
// user escapes them, so the name shows as it is in the assistant's answer.
func TestDeployReplyEscapesMarkdownInTheAppsName(t *testing.T) {
	result := deployReply(t.Context(), domainStore{domain: "h.ts.net"}, App{Slug: "say-hi", Name: `Say "hi" *now* [x]_y_ ` + "`z` <b> a|b ~c~ \\", Link: "https://h.ts.net:8400/"}, true, "")

	msg := result.Content[1].(*mcp.TextContent).Text
	want := `**Say "hi" \*now\* \[x\]\_y\_ ` + "\\`z\\` \\<b\\> a\\|b \\~c\\~ \\\\** is updated, at the same link: https://h.ts.net:8400/\n"
	assert.True(t, strings.HasPrefix(msg, want), "deployReply's message = %q, want it to start %q", msg, want)
}
