package storetest_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/storetest"
)

func TestNewServiceRunsOnTheFakeClockAndIDs(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	service, _ := storetest.NewService(t, now, fake.NewTailnet(fake.TailnetDomain))

	app, err := service.Deploy(t.Context(), []byte("<title>Todo</title>"))
	require.NoError(t, err)

	assert.Equal(t, "id-1", app.ID)
	assert.WithinDuration(t, now, app.CreatedAt, 0)
}
