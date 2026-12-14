package mcpserver

import "testing"

func TestStorePage(t *testing.T) {
	for link, want := range map[string]string{
		"https://humhive.tail-test.ts.net/apps/todo/": "https://humhive.tail-test.ts.net/",
		"https://127.0.0.1:8443/apps/todo/":           "https://127.0.0.1:8443/",
		"/apps/todo/":                                 "",
		"https://bad host/":                           "",
	} {
		if got := storePage(link); got != want {
			t.Errorf("storePage(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestStorePageNote(t *testing.T) {
	if got := storePageNote("https://h.ts.net/apps/todo/", "page %s."); got != "page https://h.ts.net/." {
		t.Errorf("storePageNote with a link = %q", got)
	}
	if got := storePageNote("/apps/todo/", "page %s."); got != "" {
		t.Errorf("storePageNote without an address = %q, want nothing", got)
	}
}
