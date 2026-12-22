package user_test

import (
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func newUserAPI(t *testing.T) (*testutil.API, user.User, string, *platformAuth.JWTService) {
	t.Helper()
	db, _, jwt := testutil.AuthFixture(t)
	account := user.User{Email: "profile@example.com", Name: "Profile User", AvatarURL: "https://example.com/avatar.png"}
	require.NoError(t, db.Create(&account).Error)
	require.NoError(t, db.First(&account, account.ID).Error)

	token, err := jwt.GenerateToken(account.ID)
	require.NoError(t, err)

	handler := user.NewHandler(user.NewService(user.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		user.RegisterRoutes(r, handler, jwt)
	})
	return testutil.NewAPI(t, db, router), account, token, jwt
}

func TestUserHandlerReturnsOwnProfileAndOnboardingStatus(t *testing.T) {
	api, account, token, _ := newUserAPI(t)
	other := user.User{Email: "other-profile@example.com"}
	require.NoError(t, api.DB.Create(&other).Error)

	now := time.Now().UTC()
	require.NoError(t, api.DB.Create(&[]onboarding.Onboarding{
		{UserID: account.ID}, {UserID: other.ID, CompletedAt: &now},
	}).Error)

	response := api.Do(http.MethodGet, "/users/me", token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))

	profile := testutil.DecodeData[user.FindUserResponse](t, response)
	require.NotNil(t, profile.User)
	require.Equal(t, account, *profile.User)
	require.True(t, profile.RequiredOnboarding)

	require.NoError(t, api.DB.Model(&onboarding.Onboarding{}).Where("user_id = ?", account.ID).Update("completed_at", now).Error)

	response = api.Do(http.MethodGet, "/users/me", token, "")
	require.Equal(t, http.StatusOK, response.Code)

	profile = testutil.DecodeData[user.FindUserResponse](t, response)
	require.False(t, profile.RequiredOnboarding)

	for _, invalidToken := range []string{"", "invalid"} {
		response = api.Do(http.MethodGet, "/users/me", invalidToken, "")
		require.Equal(t, http.StatusUnauthorized, response.Code)
		require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
	}
}

func TestUserHandlerReportsLookupFailures(t *testing.T) {
	api, _, token, jwt := newUserAPI(t)

	unknownUserToken, err := jwt.GenerateToken(999999)
	require.NoError(t, err)

	response := api.Do(http.MethodGet, "/users/me", unknownUserToken, "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "user_lookup_failed", testutil.DecodeError(t, response).Code)

	require.NoError(t, api.DB.Migrator().DropTable(&onboarding.Onboarding{}))

	response = api.Do(http.MethodGet, "/users/me", token, "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "onboarding_lookup_failed", testutil.DecodeError(t, response).Code)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response = api.Do(http.MethodGet, "/users/me", token, "")
	require.Equal(t, http.StatusInternalServerError, response.Code)

	failure := testutil.DecodeError(t, response)
	require.Equal(t, "user_lookup_failed", failure.Code)
	require.Equal(t, "Could not load user", failure.Message)
}

func TestUpdateUserPersistsSettingsAndPreservesProfileFields(t *testing.T) {
	api, account, token, _ := newUserAPI(t)
	other := user.User{Email: "other-update@example.com"}
	require.NoError(t, api.DB.Create(&other).Error)
	for _, body := range []string{`{"morningWindowMin":30}`, `{"morningWindowMin":45}`, `{"morningWindowMin":60}`} {
		response := api.Do(http.MethodPatch, "/users/me", token, body)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		updated := testutil.DecodeData[user.User](t, response)
		require.NotNil(t, updated.MorningWindowMin)
		require.Equal(t, account.ID, updated.ID)
		require.Equal(t, account.Name, updated.Name)
		require.Equal(t, account.Email, updated.Email)
		require.Equal(t, account.AvatarURL, updated.AvatarURL)
		require.True(t, account.CreatedAt.Equal(updated.CreatedAt))
		require.NoError(t, api.DB.First(&account, account.ID).Error)
		require.Equal(t, *updated.MorningWindowMin, *account.MorningWindowMin)
	}
	require.Equal(t, 60, *account.MorningWindowMin)
	require.NoError(t, api.DB.First(&other, other.ID).Error)
	require.Nil(t, other.MorningWindowMin)
	for _, body := range []string{`{"morningWindowMin":45,"id":2}`, `{"morningWindowMin":45,"createdAt":"2020-01-01T00:00:00Z"}`} {
		response := api.Do(http.MethodPatch, "/users/me", token, body)
		require.Equal(t, http.StatusBadRequest, response.Code)
	}
}

func TestDeleteUserRemovesOnlyOwnAccountAndData(t *testing.T) {
	api, account, token, _ := newUserAPI(t)
	other := user.User{Email: "other-delete@example.com"}
	require.NoError(t, api.DB.Create(&other).Error)
	require.NoError(t, api.DB.Create(&[]onboarding.Onboarding{{UserID: account.ID}, {UserID: other.ID}}).Error)

	response := api.Do(http.MethodDelete, "/users/me", token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())

	var users, onboardings int64
	require.NoError(t, api.DB.Model(&user.User{}).Count(&users).Error)
	require.NoError(t, api.DB.Model(&onboarding.Onboarding{}).Count(&onboardings).Error)
	require.EqualValues(t, 1, users)
	require.EqualValues(t, 1, onboardings)

	response = api.Do(http.MethodDelete, "/users/me", token, "")
	require.Equal(t, http.StatusNotFound, response.Code)
}
