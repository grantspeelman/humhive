package mcpserver

import (
	"fmt"
	"net/url"
)

// storePage returns the address of the store page (https://<tailnet
// name>/), which lists every app with a QR code for the user's phone, from
// an app's link: the page is at the root of the link's origin. It returns ""
// for a link without a host, which the store never gives.
func storePage(link string) string {
	if u, err := url.Parse(link); err == nil && u.Host != "" {
		return u.Scheme + "://" + u.Host + "/"
	}
	return ""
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
