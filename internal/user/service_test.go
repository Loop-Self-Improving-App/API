package user_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/user"
)

type userRepositoryStub struct {
	findIdentity func(context.Context, string, string) (*user.AuthIdentity, error)
	findByID     func(context.Context, uint) (*user.User, error)
	completed    func(context.Context, uint) (bool, error)
}

func (r userRepositoryStub) FindAuthIdentity(ctx context.Context, provider, providerUserID string) (*user.AuthIdentity, error) {
	return r.findIdentity(ctx, provider, providerUserID)
}

func (r userRepositoryStub) FindById(ctx context.Context, id uint) (*user.User, error) {
	return r.findByID(ctx, id)
}

func (r userRepositoryStub) HasCompletedOnboarding(ctx context.Context, id uint) (bool, error) {
	return r.completed(ctx, id)
}

func TestUserServiceFindsTheAccountAttachedToTheOAuthIdentity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := user.User{ID: 42, Email: "user@example.com", Name: "Account Owner"}
	service := user.NewService(userRepositoryStub{findIdentity: func(received context.Context, provider, providerUserID string) (*user.AuthIdentity, error) {
		require.Same(t, ctx, received)
		require.Equal(t, "apple", provider)
		require.Equal(t, "provider-account", providerUserID)

		return &user.AuthIdentity{ID: 9, UserID: want.ID, User: want}, nil
	}})

	got, err := service.FindFromOAuth(ctx, "apple", "provider-account")
	require.NoError(t, err)
	require.Equal(t, want, *got)
}

func TestUserServiceUsesTheRequestedUserForProfileAndOnboarding(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := &user.User{ID: 42, Name: "Account Owner"}
	service := user.NewService(userRepositoryStub{
		findByID: func(received context.Context, id uint) (*user.User, error) {
			require.Same(t, ctx, received)
			require.Equal(t, want.ID, id)

			return want, nil
		},
		completed: func(received context.Context, id uint) (bool, error) {
			require.Same(t, ctx, received)
			require.Equal(t, want.ID, id)

			return true, nil
		},
	})

	got, err := service.FindByID(ctx, want.ID)
	require.NoError(t, err)
	require.Equal(t, want, got)

	completed, err := service.HasCompletedOnboarding(ctx, want.ID)
	require.NoError(t, err)
	require.True(t, completed)
}

func TestUserServicePropagatesRepositoryFailures(t *testing.T) {
	failure := errors.New("user lookup unavailable")
	service := user.NewService(userRepositoryStub{
		findIdentity: func(context.Context, string, string) (*user.AuthIdentity, error) { return nil, failure },
		findByID:     func(context.Context, uint) (*user.User, error) { return nil, failure },
		completed:    func(context.Context, uint) (bool, error) { return false, failure },
	})

	account, err := service.FindFromOAuth(context.Background(), "google", "user")
	require.ErrorIs(t, err, failure)
	require.Nil(t, account)

	account, err = service.FindByID(context.Background(), 42)
	require.ErrorIs(t, err, failure)
	require.Nil(t, account)

	completed, err := service.HasCompletedOnboarding(context.Background(), 42)
	require.ErrorIs(t, err, failure)
	require.False(t, completed)
}
