package storetest_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/storetest"
)

func TestNewServiceRunsOnTheFakeClockAndIDs(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	service, _ := storetest.NewService(t, now, fake.NewTailnet(fake.TailnetDomain))

	// Deployed on the store's laptop, a caller the store can tell.
	onLaptop := core.WithCaller(t.Context(), core.Caller{Loopback: true})
	app, err := service.Deploy(onLaptop, []byte("<title>Todo</title>"))
	require.NoError(t, err)

	assert.Equal(t, "id-1", app.ID)
	assert.WithinDuration(t, now, app.CreatedAt, 0)
}

func TestFullCookieJarIsAFullJar(t *testing.T) {
	r, err := http.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, err)
	r.Header.Set("Cookie", storetest.FullCookieJar())

	cookies := r.Cookies()
	if assert.Len(t, cookies, 180) {
		assert.Equal(t, "flood000", cookies[0].Name)
		assert.Len(t, cookies[0].Name+cookies[0].Value, 4096)
		assert.Equal(t, "flood179", cookies[179].Name)
		assert.Len(t, cookies[179].Name+cookies[179].Value, 4096)
	}
	assert.Greater(t, len(r.Header.Get("Cookie")), 720*1024)
}
