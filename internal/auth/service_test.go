package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/user"
)

type userFinderFunc func(context.Context, string, string) (*user.User, error)

func (f userFinderFunc) FindFromOAuth(ctx context.Context, provider, id string) (*user.User, error) {
	return f(ctx, provider, id)
}

type transactionRunnerFunc func(context.Context, func(accountWriter, onboardingWriter) error) error

func (f transactionRunnerFunc) Run(ctx context.Context, fn func(accountWriter, onboardingWriter) error) error {
	return f(ctx, fn)
}

type tokenIssuerFunc func(uint) (string, error)

func (f tokenIssuerFunc) GenerateToken(id uint) (string, error) { return f(id) }

type accountWriterStub struct {
	create   func(context.Context, *user.User) error
	identity func(context.Context, *user.AuthIdentity) error
}

func (w accountWriterStub) Create(ctx context.Context, account *user.User) error {
	return w.create(ctx, account)
}

func (w accountWriterStub) CreateAuthIdentity(ctx context.Context, identity *user.AuthIdentity) error {
	return w.identity(ctx, identity)
}

type onboardingWriterFunc func(context.Context, *onboarding.Onboarding) error

func (f onboardingWriterFunc) Create(ctx context.Context, record *onboarding.Onboarding) error {
	return f(ctx, record)
}

func TestAuthServiceReturningAccountSkipsCreation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := NewService(
		userFinderFunc(func(received context.Context, provider, providerID string) (*user.User, error) {
			require.Same(t, ctx, received)
			require.Equal(t, "google", provider)
			require.Equal(t, "provider-account", providerID)

			return &user.User{ID: 42}, nil
		}),
		nil, // A returning user must never enter the account-creation transaction.
		tokenIssuerFunc(func(id uint) (string, error) {
			require.Equal(t, uint(42), id)

			return "existing-account-token", nil
		}),
	)

	token, err := service.Authenticate(ctx, user.AuthIdentity{Provider: "google", ProviderUserID: "provider-account"}, user.User{ID: 999})
	require.NoError(t, err)
	require.Equal(t, "existing-account-token", token)
}

func TestAuthServicePreparesNewAccountBeforeIssuingToken(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	profile := user.User{Email: "new@example.com", Name: "New User", AvatarURL: "https://example.com/avatar.png"}
	identity := user.AuthIdentity{Provider: "apple", ProviderUserID: "new-provider-account"}
	var calls []string
	transactionFinished := false
	writers := accountWriterStub{
		create: func(received context.Context, account *user.User) error {
			require.Same(t, ctx, received)
			require.Equal(t, profile, *account)

			account.ID = 42
			calls = append(calls, "account")
			return nil
		},
		identity: func(received context.Context, saved *user.AuthIdentity) error {
			require.Same(t, ctx, received)
			require.Equal(t, identity.Provider, saved.Provider)
			require.Equal(t, identity.ProviderUserID, saved.ProviderUserID)
			require.Equal(t, uint(42), saved.UserID)

			calls = append(calls, "identity")
			return nil
		},
	}
	onboardings := onboardingWriterFunc(func(received context.Context, record *onboarding.Onboarding) error {
		require.Same(t, ctx, received)
		require.Equal(t, uint(42), record.UserID)
		require.NotNil(t, record.Answers)
		require.Empty(t, record.Answers)
		require.Zero(t, record.CurrentStep)
		require.Nil(t, record.CompletedAt)

		calls = append(calls, "onboarding")
		return nil
	})
	service := NewService(
		userFinderFunc(func(context.Context, string, string) (*user.User, error) { return nil, platformerrors.UserNotFound }),
		transactionRunnerFunc(func(received context.Context, fn func(accountWriter, onboardingWriter) error) error {
			require.Same(t, ctx, received)

			if err := fn(writers, onboardings); err != nil {
				return err
			}
			transactionFinished = true
			return nil
		}),
		tokenIssuerFunc(func(id uint) (string, error) {
			require.True(t, transactionFinished, "do not issue a token before account setup finishes")
			require.Equal(t, uint(42), id)

			calls = append(calls, "token")
			return "new-account-token", nil
		}),
	)

	token, err := service.Authenticate(ctx, identity, profile)
	require.NoError(t, err)
	require.Equal(t, "new-account-token", token)
	require.Equal(t, []string{"account", "identity", "onboarding", "token"}, calls)
}

func TestAuthServiceStopsWhenAccountSetupFails(t *testing.T) {
	for index, stage := range []string{"account", "identity", "onboarding"} {
		t.Run(stage, func(t *testing.T) {
			failure := errors.New("could not save " + stage)
			var calls []string
			save := func(current string) error {
				calls = append(calls, current)
				if current == stage {
					return failure
				}
				return nil
			}
			writers := accountWriterStub{
				create: func(_ context.Context, account *user.User) error {
					account.ID = 42
					return save("account")
				},
				identity: func(context.Context, *user.AuthIdentity) error { return save("identity") },
			}
			service := NewService(
				userFinderFunc(func(context.Context, string, string) (*user.User, error) { return nil, platformerrors.UserNotFound }),
				transactionRunnerFunc(func(_ context.Context, fn func(accountWriter, onboardingWriter) error) error {
					return fn(writers, onboardingWriterFunc(func(context.Context, *onboarding.Onboarding) error { return save("onboarding") }))
				}),
				nil, // Issuing a token after any setup failure would panic and fail the test.
			)

			token, err := service.Authenticate(context.Background(), user.AuthIdentity{}, user.User{})
			require.ErrorIs(t, err, failure)
			require.Empty(t, token)
			require.Equal(t, []string{"account", "identity", "onboarding"}[:index+1], calls)
		})
	}
}

func TestAuthServiceDoesNotCreateAnAccountWhenTheLookupFails(t *testing.T) {
	failure := errors.New("database unavailable")
	service := NewService(
		userFinderFunc(func(context.Context, string, string) (*user.User, error) { return nil, failure }),
		nil, // Starting the account-creation transaction would panic and fail the test.
		nil,
	)

	token, err := service.Authenticate(context.Background(), user.AuthIdentity{}, user.User{})
	require.ErrorIs(t, err, failure)
	require.Empty(t, token)
}

func TestAuthServicePropagatesTransactionAndTokenFailures(t *testing.T) {
	failure := errors.New("transaction unavailable")
	service := NewService(
		userFinderFunc(func(context.Context, string, string) (*user.User, error) { return nil, platformerrors.UserNotFound }),
		transactionRunnerFunc(func(context.Context, func(accountWriter, onboardingWriter) error) error { return failure }),
		nil,
	)

	token, err := service.Authenticate(context.Background(), user.AuthIdentity{}, user.User{})
	require.ErrorIs(t, err, failure)
	require.Empty(t, token)

	failure = errors.New("could not sign token")
	service = NewService(
		userFinderFunc(func(context.Context, string, string) (*user.User, error) { return &user.User{ID: 42}, nil }),
		nil,
		tokenIssuerFunc(func(uint) (string, error) { return "", failure }),
	)

	token, err = service.Authenticate(context.Background(), user.AuthIdentity{}, user.User{})
	require.ErrorIs(t, err, failure)
	require.Empty(t, token)
}
