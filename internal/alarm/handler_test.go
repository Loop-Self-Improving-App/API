package alarm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/httpx"
	platformAuth "loop.com/server/internal/platform/auth"
)

// Unit tests for the handler paths that must stop before the service is used:
// a missing user or an invalid body. The handler gets a nil
// service, so reaching it would panic and fail the test.

func newUnitRouter() http.Handler {
	handler := alarm.NewHandler(nil)

	router := chi.NewRouter()
	router.Route("/alarms", func(r chi.Router) {
		r.Get("/", handler.ListAlarms)
		r.Put("/", handler.SyncAlarms)
	})
	return router
}

func serve(t *testing.T, router http.Handler, method, path, body string, userID *uint) (int, httpx.ErrorBody) {
	t.Helper()

	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if userID != nil {
		request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, *userID))
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	var envelope httpx.ErrorResponse
	_ = json.Unmarshal(response.Body.Bytes(), &envelope)
	return response.Code, envelope.Error
}

func TestHandlersRequireAnAuthenticatedUser(t *testing.T) {
	router := newUnitRouter()

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			status, body := serve(t, router, method, "/alarms", `{"alarms": []}`, nil)
			require.Equal(t, http.StatusUnauthorized, status)
			require.Equal(t, "unauthorized", body.Code)
		})
	}
}

func TestSyncRejectsInvalidBodiesBeforeSaving(t *testing.T) {
	router := newUnitRouter()
	userID := uint(1)

	tests := []struct {
		name, body string
		status     int
		message    string
	}{
		{"missing list", `{}`, http.StatusUnprocessableEntity, "alarms failed on required"},
		{"unknown field", `{"alarms": [], "userId": 2}`, http.StatusBadRequest, `Request body contains unknown field "userId"`},
		{"empty body", ``, http.StatusBadRequest, "Request body must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := serve(t, router, http.MethodPut, "/alarms", tt.body, &userID)
			require.Equal(t, tt.status, status)
			require.Equal(t, "invalid_request_body", body.Code)
			require.Equal(t, tt.message, body.Message)
		})
	}
}
