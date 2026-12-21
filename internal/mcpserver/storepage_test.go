package mcpserver

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

// domainStore is a Store whose Domain answers domain, or err; nothing else
// is called on it.
type domainStore struct {
	Store
	domain string
	err    error
}

func (s domainStore) Domain(context.Context) (string, error) { return s.domain, s.err }

func TestStorePage(t *testing.T) {
	for _, tt := range []struct {
		store domainStore
		want  string
	}{
		{domainStore{domain: "humhive.tail-test.ts.net"}, "https://humhive.tail-test.ts.net/"},
		// The e2e build's local tailnet joins as an address with a port.
		{domainStore{domain: "127.0.0.1:41235"}, "https://127.0.0.1:41235/"},
		// Not joined yet.
		{domainStore{}, ""},
		{domainStore{err: errors.New("the store isn't running")}, ""},
	} {
		assert.Equal(t, tt.want, storePage(t.Context(), tt.store), "storePage with domain %q and error %v", tt.store.domain, tt.store.err)
	}
}

func TestStorePageNote(t *testing.T) {
	assert.Equal(t, "page https://h.ts.net/.", storePageNote(t.Context(), domainStore{domain: "h.ts.net"}, "page %s."))
	assert.Empty(t, storePageNote(t.Context(), domainStore{}, "page %s."))
}
