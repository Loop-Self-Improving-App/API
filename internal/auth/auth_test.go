package auth_test

import (
	"context"
	"errors"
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

// fakeProvider stands in for Google or Apple, so no real account or network is
// needed. Every sign-in returns the same person.
type fakeProvider struct {
	faux.Provider
	name string
}

func (p *fakeProvider) Name() string { return p.name }

func (p *fakeProvider) FetchUser(session goth.Session) (goth.User, error) {
	person, err := p.Provider.FetchUser(session)
	person.Provider = p.name
	person.UserID = "provider-id"
	person.Email = "sam@example.com"
	person.FirstName = "Sam"
	person.LastName = "Lee"
	return person, err
}

// newRouter serves the sign-in routes with the fake providers. Goth keeps its
// providers in global variables, so these tests must not use t.Parallel().
func newRouter(service *auth.Service) http.Handler {
	goth.ClearProviders()
	goth.UseProviders(&fakeProvider{name: "google"}, &fakeProvider{name: "apple"})
	gothic.Store = sessions.NewCookieStore([]byte("test-only-session-key-32-bytes!!"))

	router := chi.NewRouter()
	auth.RegisterRoutes(router, auth.NewHandler(service, false))
	return router
}

func newAuthAPI(t *testing.T) (*gorm.DB, *platformAuth.JWTService, http.Handler) {
	t.Helper()

	db, service, jwt := testutil.AuthFixture(t)
	return db, jwt, newRouter(service)
}

func get(router http.Handler, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

// beginSignIn opens the sign-in page. It returns the session cookie, and the
// state value that the provider must send back.
func beginSignIn(t *testing.T, router http.Handler, provider string) (*http.Cookie, string) {
	t.Helper()

	response := get(router, "/auth/"+provider)
	require.Equal(t, http.StatusTemporaryRedirect, response.Code, response.Body.String())

	location, err := response.Result().Location()
	require.NoError(t, err)

	cookies := response.Result().Cookies()
	require.NotEmpty(t, cookies)
	return cookies[0], location.Query().Get("state")
}

// signIn goes through the whole sign-in and returns the final response.
func signIn(t *testing.T, router http.Handler, provider string) *httptest.ResponseRecorder {
	t.Helper()

	cookie, state := beginSignIn(t, router, provider)
	return get(router, "/auth/"+provider+"/callback?code=test&state="+url.QueryEscape(state), cookie)
}

// signedInUser checks the redirect back to the app and returns the token's user ID.
func signedInUser(t *testing.T, jwt *platformAuth.JWTService, response *httptest.ResponseRecorder) uint {
	t.Helper()

	require.Equal(t, http.StatusFound, response.Code, response.Body.String())

	location, err := response.Result().Location()
	require.NoError(t, err)
	require.Equal(t, "loop://auth/callback", location.Scheme+"://"+location.Host+location.Path)

	token, err := jwt.ValidateToken(location.Query().Get("token"))
	require.NoError(t, err)

	userID, err := jwt.ExtractUserID(token)
	require.NoError(t, err)
	return userID
}

// requireAccounts checks that each account has one user, identity and onboarding row.
func requireAccounts(t *testing.T, db *gorm.DB, want int64) {
	t.Helper()

	for _, model := range []any{&user.User{}, &user.AuthIdentity{}, &onboarding.Onboarding{}} {
		var count int64
		
		require.NoError(t, db.Model(model).Count(&count).Error)
		require.Equal(t, want, count, "%T rows", model)
	}
}

func TestSignInCreatesAccount(t *testing.T) {
	db, jwt, router := newAuthAPI(t)

	userID := signedInUser(t, jwt, signIn(t, router, "google"))

	requireAccounts(t, db, 1)

	var account user.User
	require.NoError(t, db.First(&account, userID).Error)
	require.Equal(t, "sam@example.com", account.Email)
	require.Equal(t, "Sam Lee", account.Name)

	var identity user.AuthIdentity
	require.NoError(t, db.First(&identity, "user_id = ?", userID).Error)
	require.Equal(t, "google", identity.Provider)
	require.Equal(t, "provider-id", identity.ProviderUserID)

	var record onboarding.Onboarding
	require.NoError(t, db.First(&record, "user_id = ?", userID).Error)
	require.Nil(t, record.CompletedAt)
}

func TestSignInAgainKeepsAccount(t *testing.T) {
	db, jwt, router := newAuthAPI(t)

	first := signedInUser(t, jwt, signIn(t, router, "google"))
	require.NoError(t, db.Model(&onboarding.Onboarding{}).Where("user_id = ?", first).Update("current_step", 2).Error)

	second := signedInUser(t, jwt, signIn(t, router, "google"))

	require.Equal(t, first, second)
	requireAccounts(t, db, 1)

	var record onboarding.Onboarding
	require.NoError(t, db.First(&record, "user_id = ?", first).Error)
	require.Equal(t, 2, record.CurrentStep, "onboarding progress must survive")
}

func TestSignInKeepsProvidersSeparate(t *testing.T) {
	db, jwt, router := newAuthAPI(t)

	// Both providers send the same ID, but they are different accounts.
	google := signedInUser(t, jwt, signIn(t, router, "google"))
	apple := signedInUser(t, jwt, signIn(t, router, "apple"))

	require.NotEqual(t, google, apple)
	requireAccounts(t, db, 2)
}

func TestFailedSignInSavesNothing(t *testing.T) {
	db, _, router := newAuthAPI(t)

	// Onboarding is saved last, so this fails after the user and identity are saved.
	require.NoError(t, db.Exec(`ALTER TABLE onboardings ADD CONSTRAINT reject_all CHECK (false)`).Error)

	response := signIn(t, router, "google")

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Empty(t, response.Header().Get("Location"))
	requireAccounts(t, db, 0)
}

func TestSignInDatabaseDown(t *testing.T) {
	db, _, router := newAuthAPI(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := signIn(t, router, "google")

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "authentication_failed", testutil.DecodeError(t, response).Code)
	require.Empty(t, response.Header().Get("Location"))
}

func TestSignInRejectsBadCallback(t *testing.T) {
	// No service: a bad callback must be rejected before any account is touched.
	router := newRouter(nil)
	cookie, state := beginSignIn(t, router, "google")
	callback := "/auth/google/callback?code=test&state="

	tests := []struct {
		name     string
		response *httptest.ResponseRecorder
	}{
		{"wrong state", get(router, callback+"forged", cookie)},
		{"missing cookie", get(router, callback+url.QueryEscape(state))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, http.StatusUnauthorized, tt.response.Code)
			require.Equal(t, "authentication_failed", testutil.DecodeError(t, tt.response).Code)
			require.Empty(t, tt.response.Header().Get("Location"))
		})
	}
}

func TestSignInRejectsUnknownProvider(t *testing.T) {
	router := newRouter(nil)

	require.Equal(t, http.StatusBadRequest, get(router, "/auth/unknown").Code)
	require.Equal(t, http.StatusUnauthorized, get(router, "/auth/unknown/callback").Code)
}

type brokenLookup struct{ err error }

func (b brokenLookup) FindFromOAuth(context.Context, string, string) (*user.User, error) {
	return nil, b.err
}

// A failed lookup does not mean the user is new, so it must not create an account.
func TestFailedLookupCreatesNothing(t *testing.T) {
	lookup := brokenLookup{errors.New("lookup failed")}

	// Creating an account would use the nil transactions and panic.
	service := auth.NewService(lookup, nil, nil)
	_, err := service.Authenticate(context.Background(), user.AuthIdentity{}, user.User{})

	require.ErrorIs(t, err, lookup.err)
}
