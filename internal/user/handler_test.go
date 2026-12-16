package user_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/httpx"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func TestFindUserRejectsMissingAuthenticationBeforeCallingService(t *testing.T) {
	response := httptest.NewRecorder()
	user.NewHandler(nil).FindUser(response, httptest.NewRequest(http.MethodGet, "/users/me", nil))
	require.Equal(t, http.StatusUnauthorized, response.Code)
	require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
}

func TestFindUserResponseJSON(t *testing.T) {
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	response := httptest.NewRecorder()

	httpx.JSON(response, http.StatusOK, user.FindUserResponse{
		User: &user.User{
			ID:        1,
			Email:     "Alex@example.com",
			Name:      "Alex",
			AvatarURL: "https://example.com/Avatar.png",
			CreatedAt: now,
			UpdatedAt: now,
		},
		RequiredOnboarding: true,
	})

	require.JSONEq(t, `{
		"data": {
			"user": {
				"id": 1,
				"email": "Alex@example.com",
				"name": "Alex",
				"avatarUrl": "https://example.com/Avatar.png",
				"createdAt": "2026-12-15T08:00:00Z",
				"updatedAt": "2026-12-15T08:00:00Z"
			},
			"requiresOnboarding": true
		}
	}`, response.Body.String())
}
