package app_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/app"
	"loop.com/server/internal/config"
)

// get calls the real app router without a login. There is no database, so it
// only works for requests that stop before reaching one.
func get(environment, path string) int {
	application := app.New(config.Config{Environment: environment}, slog.New(slog.DiscardHandler), nil)

	response := httptest.NewRecorder()
	application.Router().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response.Code
}

// One path per feature is enough: each feature tests its own routes.
func TestFeaturesAreRegistered(t *testing.T) {
	for _, path := range []string{
		"/health/live",
		"/api/v1/auth/google",
		"/api/v1/users/me",
		"/api/v1/onboarding/update",
		"/api/v1/alarms",
		"/api/v1/tasks",
	} {
		require.NotEqual(t, http.StatusNotFound, get("production", path), path)
	}
}

func TestDocsOnlyInDevelopment(t *testing.T) {
	require.Equal(t, http.StatusOK, get("development", "/docs"))
	require.Equal(t, http.StatusNotFound, get("production", "/docs"))
}
