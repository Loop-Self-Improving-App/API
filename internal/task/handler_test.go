package task_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
)

func TestTaskHandlersRejectMissingAuthenticationBeforeCallingService(t *testing.T) {
	handler := task.NewHandler(nil)
	for name, handle := range map[string]http.HandlerFunc{"get pool": handler.GetPool, "update pool": handler.UpdatePool} {
		t.Run(name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handle(response, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"taskIds":[1]}`)))
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
		})
	}
}

func TestTaskHandlerRejectsInvalidRequestsBeforeCallingService(t *testing.T) {
	tests := []struct {
		name, body, contentType string
		status                  int
	}{
		{"empty body", "", "application/json", 400},
		{"malformed JSON", `{"taskIds":`, "application/json", 400},
		{"wrong ID type", `{"taskIds":["one"]}`, "application/json", 400},
		{"unknown field", `{"taskIds":[1],"userId":2}`, "application/json", 400},
		{"trailing JSON", `{"taskIds":[1]} {}`, "application/json", 400},
		{"unsupported media type", `{"taskIds":[1]}`, "text/plain", 415},
		{"body too large", `{"taskIds":[` + strings.Repeat(" ", 1048576) + `1]}`, "application/json", 413},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tt.body))
			request.Header.Set("Content-Type", tt.contentType)
			request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
			response := httptest.NewRecorder()
			task.NewHandler(nil).UpdatePool(response, request)
			require.Equal(t, tt.status, response.Code, response.Body.String())
			require.Equal(t, "invalid_request_body", testutil.DecodeError(t, response).Code)
		})
	}
}
