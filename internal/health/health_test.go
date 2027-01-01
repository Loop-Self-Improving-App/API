package health_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/health"
	"loop.com/server/internal/testutil"
)

// The deploy script waits for this endpoint, so it must notice a dead database.
func TestReady(t *testing.T) {
	db := testutil.NewtDB(t)

	ready := func() int {
		response := httptest.NewRecorder()
		health.NewHandler(db).Ready(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
		return response.Code
	}

	require.Equal(t, http.StatusNoContent, ready())

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	require.Equal(t, http.StatusServiceUnavailable, ready())
}
