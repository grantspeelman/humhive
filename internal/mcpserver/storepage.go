package mcpserver

import (
	"fmt"
	"net/url"
	"strings"
)

// storePage returns the address of the store page (https://<tailnet
// name>/) from an app's link: each app is at the root of a port of its own
// on the store's name (https://<tailnet name>:<port>/, ADR 0028), and the
// page is at the root of the same name on the default port, 443. The page
// lists, each with a QR code for the user's phone, the apps the person
// looking may open: every app for the admin, who is the MCP server's user.
// It returns "" for a link without a host, which the store never gives.
func storePage(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return ""
	}
	host := u.Hostname()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host + "/"
}

// storePageNote returns format (with one %s) filled in with the store
// page's address from link, or "" when there's no address, so a reply never
// names an empty one.
func storePageNote(link, format string) string {
	page := storePage(link)
	if page == "" {
		return ""
	}
	return fmt.Sprintf(format, page)
}
