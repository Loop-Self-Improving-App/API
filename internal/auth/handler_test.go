package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/sessions"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/auth"
	"loop.com/server/internal/testutil"
)

// Goth's provider registry and session store are global. Restore both after
// each test, and keep these tests sequential.
func useFakeGoogle(t *testing.T) {
	t.Helper()
	previousProviders := goth.GetProviders()
	previousStore := gothic.Store
	goth.ClearProviders()
	goth.UseProviders(&fakeGoogle{})
	gothic.Store = sessions.NewCookieStore([]byte("test-only-session-key-32-bytes!!"))
	t.Cleanup(func() {
		goth.ClearProviders()
		for _, provider := range previousProviders {
			goth.UseProviders(provider)
		}
		gothic.Store = previousStore
	})
}

func newAuthHandlerRouter(t *testing.T) http.Handler {
	t.Helper()
	useFakeGoogle(t)
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		auth.RegisterRoutes(r, auth.NewHandler(nil, false))
	})
	return router
}

func TestAuthHandlerBeginsSignInWithoutCallingService(t *testing.T) {
	router := newAuthHandlerRouter(t)
	cookie, state := beginSignIn(t, router)
	require.NotEmpty(t, cookie.Value)
	require.NotEmpty(t, state)
}

func TestAuthHandlerRejectsCallbacksBeforeCallingService(t *testing.T) {
	for _, name := range []string{"missing session", "wrong state"} {
		t.Run(name, func(t *testing.T) {
			router := newAuthHandlerRouter(t)
			cookie, state := beginSignIn(t, router)
			if name == "missing session" {
				cookie = nil
			} else {
				state = "forged-state"
			}
			response := completeSignIn(router, cookie, state)
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Equal(t, "authentication_failed", testutil.DecodeError(t, response).Code)
			require.Empty(t, response.Header().Get("Location"))
		})
	}
}

func TestAuthHandlerRejectsUnsupportedProviders(t *testing.T) {
	router := newAuthHandlerRouter(t)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/auth/unsupported", nil))
	require.Equal(t, http.StatusBadRequest, response.Code)
	require.Empty(t, response.Header().Get("Location"))

	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/auth/unsupported/callback", nil))
	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.Equal(t, "authentication_failed", testutil.DecodeError(t, response).Code)
}
