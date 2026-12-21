package mcpserver

import (
	"context"
	"fmt"
)

// storePage returns the address of the store page, https://<the store's
// name on the tailnet>/, which the store's API gives (Store.Domain). The
// page lists, each with a QR code for the user's phone, the apps the person
// looking may open: every app for the admin, who is the MCP server's user.
// It returns "" until the store has joined the tailnet, and when the store
// can't say: the reply it goes in has done its work by then (an app was
// deployed or removed, or listed), and is still right without the page.
func storePage(ctx context.Context, store Store) string {
	domain, err := store.Domain(ctx)
	if err != nil || domain == "" {
		return ""
	}
	return "https://" + domain + "/"
}

// storePageNote returns format (with one %s) filled in with the store
// page's address, or "" when there's no address, so a reply never names an
// empty one.
func storePageNote(ctx context.Context, store Store, format string) string {
	page := storePage(ctx, store)
	if page == "" {
		return ""
	}
	return fmt.Sprintf(format, page)
}
