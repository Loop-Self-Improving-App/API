package user_test

import (
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/onboarding"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/task"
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
	require.NoError(t, api.DB.AutoMigrate(&alarm.Alarm{}, &task.Task{}, &task.UserTaskSelection{}))
	other := user.User{Email: "other-delete@example.com"}
	require.NoError(t, api.DB.Create(&other).Error)
	require.NoError(t, api.DB.First(&other, other.ID).Error)
	catalogue := task.Task{
		Slug: "get-up", Name: "Get Up", Description: "Walk 20 steps", AssetKey: "TaskGetUp.png",
		VerificationType: "step_count", DefaultTarget: 20, TargetUnit: "steps", IsActive: true,
	}
	require.NoError(t, api.DB.Create(&catalogue).Error)
	require.NoError(t, api.DB.First(&catalogue, catalogue.ID).Error)
	for _, owner := range []user.User{account, other} {
		require.NoError(t, api.DB.Create(&user.AuthIdentity{
			UserID: owner.ID, Provider: "google", ProviderUserID: owner.Email,
		}).Error)
		require.NoError(t, api.DB.Create(&onboarding.Onboarding{UserID: owner.ID}).Error)
		// Both enabled and disabled alarms belong to the deleted account.
		for _, enabled := range []bool{true, false} {
			require.NoError(t, api.DB.Create(&alarm.Alarm{
				ID: uuid.NewString(), UserID: owner.ID, Hour: 7, Minute: 30, RepeatDays: []alarm.Weekday{alarm.Monday}, IsEnabled: enabled,
			}).Error)
		}
		require.NoError(t, api.DB.Create(&task.UserTaskSelection{
			UserID: owner.ID, TaskID: catalogue.ID, IsEnabled: true,
		}).Error)
	}

	assertOwnedRows := func(ownerID uint, expected int64) {
		t.Helper()
		for _, model := range []any{&user.AuthIdentity{}, &onboarding.Onboarding{}, &task.UserTaskSelection{}} {
			var count int64
			require.NoError(t, api.DB.Model(model).Where("user_id = ?", ownerID).Count(&count).Error)
			require.Equal(t, expected, count, "%T for user %d", model, ownerID)
		}
		var alarms int64
		require.NoError(t, api.DB.Model(&alarm.Alarm{}).Where("user_id = ?", ownerID).Count(&alarms).Error)
		require.Equal(t, 2*expected, alarms)
	}
	for _, invalidToken := range []string{"", "invalid"} {
		response := api.Do(http.MethodDelete, "/users/me", invalidToken, "")
		require.Equal(t, http.StatusUnauthorized, response.Code)
		assertOwnedRows(account.ID, 1)
		assertOwnedRows(other.ID, 1)
	}

	response := api.Do(http.MethodDelete, "/users/me", token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	require.Empty(t, response.Body.String())
	assertOwnedRows(account.ID, 0)
	assertOwnedRows(other.ID, 1)

	var remaining []user.User
	require.NoError(t, api.DB.Find(&remaining).Error)
	require.Equal(t, []user.User{other}, remaining)
	var remainingTasks []task.Task
	require.NoError(t, api.DB.Find(&remainingTasks).Error)
	require.Equal(t, []task.Task{catalogue}, remainingTasks)

	response = api.Do(http.MethodDelete, "/users/me", token, "")
	require.Equal(t, http.StatusNotFound, response.Code)
	assertOwnedRows(other.ID, 1)
}
