package httpx_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/httpx"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/testutil"
)

func TestWriteErrorResolvesKnownAndWrappedErrors(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		status  int
		code    string
		message string
	}{
		{"wrapped not found", fmt.Errorf("lookup: %w", platformerrors.AlarmNotFound), 404, "alarm_not_found", "Alarm not found"},
		{"pool validation", platformerrors.InvalidPoolTasks, 422, "invalid_task_ids", "Every task ID must refer to a catalogue task"},
		{"completed onboarding", platformerrors.OnboardingCompleted, 409, "onboarding_completed", "Completed onboarding cannot be updated"},
		{"authentication", platformerrors.AuthenticationRequired, 401, "unauthorized", "Authentication required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			// A recognized error must win over the handler's generic fallback.
			httpx.WriteError(response, tt.err, platformerrors.TaskPoolFailed)
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.Equal(t, httpx.ErrorBody{Code: tt.code, Message: tt.message}, testutil.DecodeError(t, response))
		})
	}
}

func TestWriteErrorPreservesWrappedRequestDetails(t *testing.T) {
	for _, status := range []int{400, 413, 415, 422} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			err := fmt.Errorf("decode: %w", &httpx.MalformedRequest{Status: status, Message: "field-specific validation detail"})
			response := httptest.NewRecorder()
			httpx.WriteError(response, err, platformerrors.AlarmFailed)
			require.Equal(t, status, response.Code)
			require.Equal(t, httpx.ErrorBody{Code: "invalid_request_body", Message: "field-specific validation detail"}, testutil.DecodeError(t, response))
		})
	}
}

func TestWriteErrorUsesFallbackWithoutExposingInternalDetails(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		fallback []platformerrors.Kind
		status   int
		code     string
		message  string
	}{
		{"default", errors.New("secret database connection details"), nil, 500, "internal_server_error", "An unexpected error occurred"},
		{"task failure", errors.New("secret SQL query"), []platformerrors.Kind{platformerrors.TasksLookupFailed}, 500, "failed_to_get_tasks", "Could not load tasks"},
		{"OAuth rejection", errors.New("secret provider response"), []platformerrors.Kind{platformerrors.AuthenticationRejected}, 401, "authentication_failed", "Could not verify authentication"},
		{"OAuth failure", errors.New("secret signing key error"), []platformerrors.Kind{platformerrors.AuthenticationFailed}, 500, "authentication_failed", "Could not authenticate user"},
		{"unknown kind", platformerrors.Kind("unregistered secret error"), []platformerrors.Kind{platformerrors.TaskPoolFailed}, 500, "task_pool_failed", "Could not process task pool"},
		{"unregistered fallback", errors.New("secret"), []platformerrors.Kind{platformerrors.Kind("unknown")}, 500, "internal_server_error", "An unexpected error occurred"},
		{"same text is not the same kind", errors.New("alarm not found"), nil, 500, "internal_server_error", "An unexpected error occurred"},
		{"nil error", nil, nil, 500, "internal_server_error", "An unexpected error occurred"},
		{"typed nil", (*httpx.MalformedRequest)(nil), nil, 500, "internal_server_error", "An unexpected error occurred"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			httpx.WriteError(response, tt.err, tt.fallback...)
			require.Equal(t, tt.status, response.Code)
			require.Equal(t, httpx.ErrorBody{Code: tt.code, Message: tt.message}, testutil.DecodeError(t, response))
			require.NotContains(t, response.Body.String(), "secret")
		})
	}
}

func TestWriteTextErrorPreservesReadinessResponse(t *testing.T) {
	response := httptest.NewRecorder()
	httpx.WriteTextError(response, errors.New("secret database connection details"), platformerrors.DatabaseUnavailable)
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Equal(t, "text/plain; charset=utf-8", response.Header().Get("Content-Type"))
	require.Equal(t, "database unavailable\n", response.Body.String())
}
