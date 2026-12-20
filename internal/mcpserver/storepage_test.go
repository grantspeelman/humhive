package mcpserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStorePage(t *testing.T) {
	for link, want := range map[string]string{
		"https://humhive.tail-test.ts.net/apps/todo/": "https://humhive.tail-test.ts.net/",
		"https://127.0.0.1:8443/apps/todo/":           "https://127.0.0.1:8443/",
		"/apps/todo/":                                 "",
		"https://bad host/":                           "",
	} {
		assert.Equal(t, want, storePage(link), "storePage(%q)", link)
	}
}

func TestStorePageNote(t *testing.T) {
	assert.Equal(t, "page https://h.ts.net/.", storePageNote("https://h.ts.net/apps/todo/", "page %s."))
	assert.Empty(t, storePageNote("/apps/todo/", "page %s."))

}
