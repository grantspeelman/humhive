package mcpserver

import "net/url"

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
