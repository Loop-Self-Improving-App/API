package onboarding_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

const (
	updatePath   = "/onboarding/update"
	completePath = "/onboarding/complete"

	draft = `{"answers":{"goal":"sleep better"},"currentStep":3}`
)

type account struct {
	id    uint
	token string
}

// newOnboardingAPI returns the onboarding API on a real database, and two users
// who chose a morning window but have not finished onboarding.
func newOnboardingAPI(t *testing.T) (*testutil.API, account, account) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)

	newAccount := func(email string) account {
		window := 30
		owner := user.User{Email: email, MorningWindowMin: &window}
		require.NoError(t, db.Create(&owner).Error)
		require.NoError(t, db.Create(&onboarding.Onboarding{UserID: owner.ID}).Error)

		token, err := jwt.GenerateToken(owner.ID)
		require.NoError(t, err)
		return account{owner.ID, token}
	}

	handler := onboarding.NewHandler(onboarding.NewService(onboarding.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		onboarding.RegisterRoutes(r, handler, jwt)
	})

	return testutil.NewAPI(t, db, router), newAccount("a@example.com"), newAccount("b@example.com")
}

// save sends a request that must succeed.
func save(t *testing.T, api *testutil.API, path, token, body string) {
	t.Helper()

	response := api.Do(http.MethodPatch, path, token, body)
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
}

// saved reads a user's onboarding straight from the database, because the API
// has no endpoint for it.
func saved(t *testing.T, api *testutil.API, userID uint) onboarding.Onboarding {
	t.Helper()

	var record onboarding.Onboarding
	require.NoError(t, api.DB.First(&record, "user_id = ?", userID).Error)
	return record
}

func TestUpdateSavesDraft(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)

	save(t, api, updatePath, a.token, draft)

	record := saved(t, api, a.id)
	require.Equal(t, `"sleep better"`, string(record.Answers["goal"]))
	require.Equal(t, 3, record.CurrentStep)
	require.Nil(t, record.CompletedAt, "a draft is not finished")
}

func TestUpdateReplacesDraft(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)
	save(t, api, updatePath, a.token, draft)

	save(t, api, updatePath, a.token, `{"answers":{},"currentStep":0}`)

	record := saved(t, api, a.id)
	require.Empty(t, record.Answers)
	require.Zero(t, record.CurrentStep)
}

func TestCompleteSavesAnswers(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)

	save(t, api, completePath, a.token, draft)

	record := saved(t, api, a.id)
	require.Equal(t, `"sleep better"`, string(record.Answers["goal"]))
	require.Equal(t, 3, record.CurrentStep)
	require.NotNil(t, record.CompletedAt)
}

func TestCompleteNeedsMorningWindow(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)
	require.NoError(t, api.DB.Model(&user.User{}).Where("id = ?", a.id).Update("morning_window_min", nil).Error)

	response := api.Do(http.MethodPatch, completePath, a.token, draft)

	require.Equal(t, http.StatusUnprocessableEntity, response.Code)
	require.Equal(t, "morning_window_required", testutil.DecodeError(t, response).Code)
	require.Nil(t, saved(t, api, a.id).CompletedAt)
}

func TestCompletedCannotChange(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)
	save(t, api, completePath, a.token, draft)
	before := saved(t, api, a.id)

	response := api.Do(http.MethodPatch, updatePath, a.token, `{"answers":{},"currentStep":1}`)
	require.Equal(t, http.StatusConflict, response.Code)
	require.Equal(t, "onboarding_completed", testutil.DecodeError(t, response).Code)

	// The phone may send complete twice. That is fine, but changes nothing.
	save(t, api, completePath, a.token, `{"answers":{},"currentStep":1}`)

	require.Equal(t, before, saved(t, api, a.id))
}

func TestOnboardingKeepsUsersSeparate(t *testing.T) {
	api, a, b := newOnboardingAPI(t)
	before := saved(t, api, b.id)

	save(t, api, updatePath, a.token, draft)
	save(t, api, completePath, a.token, draft)

	require.Equal(t, before, saved(t, api, b.id))
}

func TestOnboardingNotFound(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)
	require.NoError(t, api.DB.Delete(&onboarding.Onboarding{}, "user_id = ?", a.id).Error)

	for _, path := range []string{updatePath, completePath} {
		response := api.Do(http.MethodPatch, path, a.token, draft)
		require.Equal(t, http.StatusNotFound, response.Code, path)
		require.Equal(t, "onboarding_not_found", testutil.DecodeError(t, response).Code)
	}
}

func TestOnboardingRequiresLogin(t *testing.T) {
	api, _, _ := newOnboardingAPI(t)

	for _, path := range []string{updatePath, completePath} {
		response := api.Do(http.MethodPatch, path, "", draft)
		require.Equal(t, http.StatusUnauthorized, response.Code, path)
	}
}

func TestOnboardingDatabaseDown(t *testing.T) {
	api, a, _ := newOnboardingAPI(t)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, path := range []string{updatePath, completePath} {
		response := api.Do(http.MethodPatch, path, a.token, draft)
		require.Equal(t, http.StatusInternalServerError, response.Code, path)
	}
}

func TestOnboardingRejectsBadInput(t *testing.T) {
	// No service: bad input must be rejected before anything is saved.
	handler := onboarding.NewHandler(nil)

	tests := []struct {
		name, body string
	}{
		{"step is text", `{"answers":{},"currentStep":"one"}`},
		{"answers is a list", `{"answers":[],"currentStep":1}`},
		{"unknown field", `{"answers":{},"currentStep":1,"userId":2}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, handle := range []http.HandlerFunc{handler.UpdateOnboarding, handler.CompleteOnboarding} {
				request := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(tt.body))
				request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
				response := httptest.NewRecorder()

				handle(response, request)

				require.Equal(t, http.StatusBadRequest, response.Code)
				require.Equal(t, "invalid_request_body", testutil.DecodeError(t, response).Code)
			}
		})
	}
}
