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
// a missing user, a bad alarm ID or an invalid body. The handler gets a nil
// service, so reaching it would panic and fail the test.

func newUnitRouter() http.Handler {
	handler := alarm.NewHandler(nil)

	router := chi.NewRouter()
	router.Route("/alarms", func(r chi.Router) {
		r.Get("/", handler.ListAlarms)
		r.Post("/", handler.CreateAlarm)
		r.Post("/disable-all", handler.DisableAllAlarms)
		r.Get("/{alarmID}", handler.GetAlarm)
		r.Put("/{alarmID}", handler.UpdateAlarm)
		r.Delete("/{alarmID}", handler.DeleteAlarm)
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
	valid := `{"hour": 7, "minute": 0, "sound": "default"}`

	tests := []struct{ method, path, body string }{
		{http.MethodGet, "/alarms", ""},
		{http.MethodPost, "/alarms", valid},
		{http.MethodPost, "/alarms/disable-all", ""},
		{http.MethodGet, "/alarms/1", ""},
		{http.MethodPut, "/alarms/1", valid},
		{http.MethodDelete, "/alarms/1", ""},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			status, body := serve(t, router, tt.method, tt.path, tt.body, nil)
			require.Equal(t, http.StatusUnauthorized, status)
			require.Equal(t, "unauthorized", body.Code)
		})
	}
}

func TestHandlersRejectAnInvalidAlarmID(t *testing.T) {
	router := newUnitRouter()
	userID := uint(1)
	valid := `{"hour": 7, "minute": 0, "sound": "default"}`

	for _, id := range []string{"abc", "-1", "1.5"} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			t.Run(method+" "+id, func(t *testing.T) {
				status, body := serve(t, router, method, "/alarms/"+id, valid, &userID)
				require.Equal(t, http.StatusBadRequest, status)
				require.Equal(t, "invalid_alarm_id", body.Code)
			})
		}
	}
}

func TestCreateAndUpdateRejectInvalidBodiesBeforeSaving(t *testing.T) {
	router := newUnitRouter()
	userID := uint(1)

	tests := []struct {
		name, method, path, body string
		status                   int
		message                  string
	}{
		{"create with hour out of range", http.MethodPost, "/alarms", `{"hour": 25, "minute": 0, "sound": "default"}`, http.StatusUnprocessableEntity, "hour failed on max=23"},
		{"create with unknown field", http.MethodPost, "/alarms", `{"id": 5, "hour": 7, "minute": 0, "sound": "default"}`, http.StatusBadRequest, `Request body contains unknown field "id"`},
		{"update with unknown sound", http.MethodPut, "/alarms/1", `{"hour": 7, "minute": 0, "sound": "trumpet"}`, http.StatusUnprocessableEntity, "sound failed on oneof=default radar birds"},
		{"update with empty body", http.MethodPut, "/alarms/1", ``, http.StatusBadRequest, "Request body must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := serve(t, router, tt.method, tt.path, tt.body, &userID)
			require.Equal(t, tt.status, status)
			require.Equal(t, "invalid_request_body", body.Code)
			require.Equal(t, tt.message, body.Message)
		})
	}
}
