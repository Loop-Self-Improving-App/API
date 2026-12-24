package user_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func TestUserServiceFindsProfilesAndScopesOAuthIdentities(t *testing.T) {
	db, _, _ := testutil.AuthFixture(t)
	accounts := []user.User{
		{Email: "user-a@example.com", Name: "User A", AvatarURL: "https://example.com/a.png"},
		{Email: "user-b@example.com", Name: "User B"},
	}
	require.NoError(t, db.Create(&accounts).Error)
	require.NoError(t, db.Order("id").Find(&accounts).Error)

	identities := []user.AuthIdentity{
		{UserID: accounts[0].ID, Provider: "google", ProviderUserID: "shared-provider-id"},
		{UserID: accounts[1].ID, Provider: "apple", ProviderUserID: "shared-provider-id"},
	}
	require.NoError(t, db.Create(&identities).Error)

	service := user.NewService(user.NewRepository(db, slog.Default()))
	ctx := context.Background()
	for i, identity := range identities {
		found, err := service.FindByID(ctx, accounts[i].ID)
		require.NoError(t, err)
		require.Equal(t, accounts[i], *found)

		foundByOAuth, err := service.FindFromOAuth(ctx, identity.Provider, identity.ProviderUserID)
		require.NoError(t, err)
		require.Equal(t, *found, *foundByOAuth)
	}

	_, err := service.FindByID(ctx, 999999)
	require.ErrorIs(t, err, platformerrors.UserNotFound)

	_, err = service.FindFromOAuth(ctx, "google", "unknown")
	require.ErrorIs(t, err, platformerrors.UserNotFound)

	_, err = service.FindFromOAuth(ctx, "unknown", "shared-provider-id")
	require.ErrorIs(t, err, platformerrors.UserNotFound)

	completedAt := time.Now().UTC()
	records := []onboarding.Onboarding{{UserID: accounts[0].ID}, {UserID: accounts[1].ID, CompletedAt: &completedAt}}
	require.NoError(t, db.Create(&records).Error)

	completed, err := service.HasCompletedOnboarding(ctx, accounts[0].ID)
	require.NoError(t, err)
	require.False(t, completed, "another user's completion must not count")

	completed, err = service.HasCompletedOnboarding(ctx, accounts[1].ID)
	require.NoError(t, err)
	require.True(t, completed)
}

func TestUserServicePropagatesCanceledRequestsAndDatabaseFailures(t *testing.T) {
	db, _, _ := testutil.AuthFixture(t)
	service := user.NewService(user.NewRepository(db, slog.Default()))
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.FindByID(canceled, 1)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.FindFromOAuth(canceled, "google", "user")
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.HasCompletedOnboarding(canceled, 1)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.UpdateUser(canceled, 1, user.UpdateUserRequest{MorningWindowMin: 45})
	require.ErrorIs(t, err, context.Canceled)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = service.FindByID(context.Background(), 1)
	require.Error(t, err)

	_, err = service.FindFromOAuth(context.Background(), "google", "user")
	require.Error(t, err)

	_, err = service.HasCompletedOnboarding(context.Background(), 1)
	require.Error(t, err)

	_, err = service.UpdateUser(context.Background(), 1, user.UpdateUserRequest{MorningWindowMin: 45})
	require.Error(t, err)
}
