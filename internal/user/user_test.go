package user_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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

const (
	path      = "/users/me"
	setWindow = `{"morningWindowMin":45}`
)

type account struct {
	user.User
	token string
}

// newUserAPI returns the user API on a real database, and two users who each
// own an identity, an onboarding, an alarm and a picked task.
func newUserAPI(t *testing.T) (*testutil.API, account, account) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&alarm.Alarm{}, &task.Task{}, &task.UserTaskSelection{}))
	require.NoError(t, task.Seed(context.Background(), db))

	var picked task.Task
	require.NoError(t, db.First(&picked).Error)

	newAccount := func(name string) account {
		owner := user.User{Email: name + "@example.com", Name: name, AvatarURL: "https://example.com/" + name + ".png"}
		require.NoError(t, db.Create(&owner).Error)
		require.NoError(t, db.Create(&user.AuthIdentity{UserID: owner.ID, Provider: "google", ProviderUserID: name}).Error)
		require.NoError(t, db.Create(&onboarding.Onboarding{UserID: owner.ID}).Error)
		require.NoError(t, db.Create(&alarm.Alarm{ID: uuid.NewString(), UserID: owner.ID, RepeatDays: []alarm.Weekday{}}).Error)
		require.NoError(t, db.Create(&task.UserTaskSelection{UserID: owner.ID, TaskID: picked.ID}).Error)

		token, err := jwt.GenerateToken(owner.ID)
		require.NoError(t, err)
		return account{owner, token}
	}

	handler := user.NewHandler(user.NewService(user.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		user.RegisterRoutes(r, handler, jwt)
	})

	return testutil.NewAPI(t, db, router), newAccount("sam"), newAccount("kim")
}

func getUser(t *testing.T, api *testutil.API, token string) user.FindUserResponse {
	t.Helper()

	response := api.Do(http.MethodGet, path, token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"), "personal data must not be cached")
	return testutil.DecodeData[user.FindUserResponse](t, response)
}

func finishOnboarding(t *testing.T, api *testutil.API, userID uint) {
	t.Helper()

	require.NoError(t, api.DB.Model(&onboarding.Onboarding{}).
		Where("user_id = ?", userID).Update("completed_at", time.Now()).Error)
}

func TestGetUser(t *testing.T) {
	api, sam, _ := newUserAPI(t)

	got := getUser(t, api, sam.token).User

	require.Equal(t, sam.ID, got.ID)
	require.Equal(t, sam.Email, got.Email)
	require.Equal(t, sam.Name, got.Name)
	require.Equal(t, sam.AvatarURL, got.AvatarURL)
	require.Nil(t, got.MorningWindowMin, "not chosen yet")
}

func TestGetUserOnboarding(t *testing.T) {
	api, sam, kim := newUserAPI(t)

	finishOnboarding(t, api, kim.ID)
	require.True(t, getUser(t, api, sam.token).RequiredOnboarding, "only Kim has finished")

	finishOnboarding(t, api, sam.ID)
	require.False(t, getUser(t, api, sam.token).RequiredOnboarding)
}

func TestUpdateUserSavesWindow(t *testing.T) {
	api, sam, kim := newUserAPI(t)

	response := api.Do(http.MethodPatch, path, sam.token, setWindow)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, 45, *testutil.DecodeData[user.User](t, response).MorningWindowMin)

	saved := getUser(t, api, sam.token).User
	require.Equal(t, 45, *saved.MorningWindowMin)
	require.Equal(t, sam.Name, saved.Name, "the rest of the profile stays")
	require.Nil(t, getUser(t, api, kim.token).User.MorningWindowMin, "Kim is not changed")
}

func TestDeleteUserRemovesData(t *testing.T) {
	api, sam, kim := newUserAPI(t)

	response := api.Do(http.MethodDelete, path, sam.token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())

	for _, model := range []any{
		&user.AuthIdentity{}, &onboarding.Onboarding{}, &alarm.Alarm{}, &task.UserTaskSelection{},
	} {
		var owners []uint
		require.NoError(t, api.DB.Model(model).Pluck("user_id", &owners).Error)
		require.Equal(t, []uint{kim.ID}, owners, "%T: only Kim's row may be left", model)
	}
	require.Equal(t, kim.ID, getUser(t, api, kim.token).User.ID)
}

// A phone can still hold a valid token after the account is gone.
func TestDeletedUserNotFound(t *testing.T) {
	api, sam, _ := newUserAPI(t)
	require.NoError(t, api.DB.Delete(&user.User{}, sam.ID).Error)

	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		response := api.Do(method, path, sam.token, setWindow)
		require.Equal(t, http.StatusNotFound, response.Code, method)
		require.Equal(t, "user_not_found", testutil.DecodeError(t, response).Code)
	}
}

func TestUserRequiresLogin(t *testing.T) {
	api, _, _ := newUserAPI(t)

	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		require.Equal(t, http.StatusUnauthorized, api.Do(method, path, "", setWindow).Code, method)
	}
}

func TestUserDatabaseDown(t *testing.T) {
	api, sam, _ := newUserAPI(t)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		require.Equal(t, http.StatusInternalServerError, api.Do(method, path, sam.token, setWindow).Code, method)
	}
}

func TestUpdateUserRejectsBadInput(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
	}{
		{"missing window", `{}`, http.StatusUnprocessableEntity},
		{"window not allowed", `{"morningWindowMin":31}`, http.StatusUnprocessableEntity},
		{"changing the ID", `{"morningWindowMin":45,"id":2}`, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(tt.body))
			request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
			response := httptest.NewRecorder()

			// No service: bad input must be rejected before anything is saved.
			user.NewHandler(nil).UpdateUser(response, request)

			require.Equal(t, tt.status, response.Code)
			require.Equal(t, "invalid_request_body", testutil.DecodeError(t, response).Code)
		})
	}
}

// The phone reads these exact field names, so renaming one breaks the app.
func TestUserJSON(t *testing.T) {
	now := time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	body, err := json.Marshal(user.FindUserResponse{
		User: &user.User{
			ID: 1, Email: "sam@example.com", Name: "Sam", AvatarURL: "https://example.com/sam.png",
			CreatedAt: now, UpdatedAt: now,
		},
		RequiredOnboarding: true,
	})
	require.NoError(t, err)

	require.JSONEq(t, `{
		"user": {
			"id": 1, "email": "sam@example.com", "name": "Sam", "avatarUrl": "https://example.com/sam.png",
			"morningWindowMin": null, "createdAt": "2027-01-01T08:00:00Z", "updatedAt": "2027-01-01T08:00:00Z"
		},
		"requiresOnboarding": true
	}`, string(body))
}
