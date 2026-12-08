package auth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/sessions"
	"github.com/markbates/goth"
	"github.com/markbates/goth/gothic"
	"github.com/markbates/goth/providers/faux"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"loop.com/server/internal/auth"
	"loop.com/server/internal/onboarding"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

// These tests run the real HTTP sign-in routes (/auth/{provider} and its callback)
// against the test database. Goth's fake provider stands in for Google, so no
// network call or Google account is needed. It is registered as "google" so
// the stored identity looks exactly like a real Google sign-in.
//
// Goth keeps its provider list and cookie store in package-level variables,
// so these tests must not use t.Parallel().

// fakeGoogle is Goth's test provider under Google's name. faux.Provider always
// calls itself "faux" (its SetName does nothing), so Name and the user's
// Provider field are overridden here.
type fakeGoogle struct {
	faux.Provider
}

func (*fakeGoogle) Name() string { return "google" }

func (p *fakeGoogle) FetchUser(session goth.Session) (goth.User, error) {
	user, err := p.Provider.FetchUser(session)
	user.Provider = "google"
	return user, err
}

func newSignInRouter(t *testing.T) (*gorm.DB, *platformAuth.JWTService, http.Handler) {
	t.Helper()

	db, service, jwt := testutil.AuthFixture(t)

	goth.UseProviders(&fakeGoogle{})
	gothic.Store = sessions.NewCookieStore([]byte("test-only-session-key-32-bytes!!"))
	t.Cleanup(goth.ClearProviders)

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		auth.RegisterRoutes(r, auth.NewHandler(service))
	})

	return db, jwt, router
}

// beginSignIn starts the OAuth flow like the app's web sheet does, and returns the
// session cookie and the state value the provider would send back.
func beginSignIn(t *testing.T, router http.Handler) (*http.Cookie, string) {
	t.Helper()

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google", nil))

	require.Equal(t, http.StatusTemporaryRedirect, response.Code, response.Body.String())

	location, err := url.Parse(response.Header().Get("Location"))
	require.NoError(t, err)
	state := location.Query().Get("state")
	require.NotEmpty(t, state, "the provider redirect must carry an OAuth state")

	cookies := response.Result().Cookies()
	require.NotEmpty(t, cookies, "begin must set the OAuth session cookie")

	return cookies[0], state
}

// completeSignIn calls the callback the way the provider's redirect would.
func completeSignIn(router http.Handler, cookie *http.Cookie, state string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/auth/google/callback?code=test-code&state="+url.QueryEscape(state),
		nil,
	)
	if cookie != nil {
		request.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

// tokenFromAppRedirect checks the redirect back into the app and returns its JWT.
func tokenFromAppRedirect(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()

	require.Equal(t, http.StatusFound, response.Code, response.Body.String())

	location, err := url.Parse(response.Header().Get("Location"))
	require.NoError(t, err)
	require.Equal(t, "loop", location.Scheme)
	require.Equal(t, "auth", location.Host)
	require.Equal(t, "/callback", location.Path)

	token := location.Query().Get("token")
	require.NotEmpty(t, token)
	return token
}

func requireRowCounts(t *testing.T, db *gorm.DB, expected int64) {
	t.Helper()

	for _, model := range []any{&user.User{}, &user.AuthIdentity{}, &onboarding.Onboarding{}} {
		var count int64
		require.NoError(t, db.Model(model).Count(&count).Error)
		require.Equal(t, expected, count, "unexpected row count for %T", model)
	}
}

// AC-1: a successful provider sign-in resolves one Loop account and returns to the app.
func TestGoogleSignInCreatesAccountAndRedirectsToApp(t *testing.T) {
	db, jwt, router := newSignInRouter(t)

	cookie, state := beginSignIn(t, router)
	token := tokenFromAppRedirect(t, completeSignIn(router, cookie, state))

	requireRowCounts(t, db, 1)

	var identity user.AuthIdentity
	require.NoError(t, db.First(&identity).Error)
	require.Equal(t, "google", identity.Provider)

	parsed, err := jwt.ValidateToken(token)
	require.NoError(t, err)
	userID, err := jwt.ExtractUserID(parsed)
	require.NoError(t, err)
	require.Equal(t, identity.UserID, userID, "the token must identify the signed-in account")
}

// AC-3: signing in again with the same Google identity reuses the account.
func TestRepeatedGoogleSignInReusesTheAccount(t *testing.T) {
	db, jwt, router := newSignInRouter(t)

	var userIDs []uint
	for range 2 {
		cookie, state := beginSignIn(t, router)
		token := tokenFromAppRedirect(t, completeSignIn(router, cookie, state))

		parsed, err := jwt.ValidateToken(token)
		require.NoError(t, err)
		userID, err := jwt.ExtractUserID(parsed)
		require.NoError(t, err)
		userIDs = append(userIDs, userID)
	}

	require.Equal(t, userIDs[0], userIDs[1])
	requireRowCounts(t, db, 1)
}

// AC-2: an invalid callback is rejected and leaves no account behind.
func TestInvalidGoogleCallbackIsRejectedWithoutCreatingAnAccount(t *testing.T) {
	cases := map[string]func(t *testing.T, router http.Handler) *httptest.ResponseRecorder{
		"state does not match the session": func(t *testing.T, router http.Handler) *httptest.ResponseRecorder {
			cookie, _ := beginSignIn(t, router)
			return completeSignIn(router, cookie, "forged-state")
		},
		"no session cookie from begin": func(t *testing.T, router http.Handler) *httptest.ResponseRecorder {
			_, state := beginSignIn(t, router)
			return completeSignIn(router, nil, state)
		},
	}

	for name, callback := range cases {
		t.Run(name, func(t *testing.T) {
			db, _, router := newSignInRouter(t)

			response := callback(t, router)

			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Contains(t, response.Body.String(), "authentication_failed")
			require.Empty(t, response.Header().Get("Location"), "a rejected sign-in must not redirect to the app")
			requireRowCounts(t, db, 0)
		})
	}
}
