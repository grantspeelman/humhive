package mcpserver

import "testing"

func TestStorePage(t *testing.T) {
	for link, want := range map[string]string{
		"https://humhive.tail-test.ts.net:8400/": "https://humhive.tail-test.ts.net/",
		"https://humhive.tail-test.ts.net/":      "https://humhive.tail-test.ts.net/",
		"https://[fd7a:115c::1]:8400/":           "https://[fd7a:115c::1]/",
		"/":                                      "",
		"https://bad host/":                      "",
	} {
		if got := storePage(link); got != want {
			t.Errorf("storePage(%q) = %q, want %q", link, got, want)
		}
	}
}

func TestStorePageNote(t *testing.T) {
	if got := storePageNote("https://h.ts.net:8400/", "page %s."); got != "page https://h.ts.net/." {
		t.Errorf("storePageNote with a link = %q", got)
	}
	if got := storePageNote("/", "page %s."); got != "" {
		t.Errorf("storePageNote without an address = %q, want nothing", got)
	}
}
