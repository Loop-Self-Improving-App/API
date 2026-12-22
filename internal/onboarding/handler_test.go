package onboarding_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/testutil"
)

func TestOnboardingHandlersRejectMissingAuthenticationBeforeCallingService(t *testing.T) {
	handler := onboarding.NewHandler(nil)
	for name, handle := range map[string]http.HandlerFunc{"update": handler.UpdateOnboarding, "complete": handler.CompleteOnboarding} {
		t.Run(name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handle(response, httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{}`)))
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
		})
	}
}

func TestOnboardingHandlersRejectInvalidRequestsBeforeCallingService(t *testing.T) {
	handler := onboarding.NewHandler(nil)
	for name, handle := range map[string]http.HandlerFunc{"update": handler.UpdateOnboarding, "complete": handler.CompleteOnboarding} {
		t.Run(name, func(t *testing.T) {
			for _, tt := range []struct {
				body, contentType string
				status            int
			}{
				{"", "application/json", 400},
				{`{"answers":`, "application/json", 400},
				{`{"currentStep":"one"}`, "application/json", 400},
				{`{"answers":{},"userId":2}`, "application/json", 400},
				{`{} {}`, "application/json", 400},
				{`{}`, "text/plain", 415},
				{`{"answers":{"goal":"` + strings.Repeat("x", 1048576) + `"}}`, "application/json", 413},
			} {
				request := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tt.body))
				request.Header.Set("Content-Type", tt.contentType)
				request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
				response := httptest.NewRecorder()
				handle(response, request)
				require.Equal(t, tt.status, response.Code, response.Body.String())
				require.Equal(t, "invalid_request_body", testutil.DecodeError(t, response).Code)
			}
		})
	}
}
