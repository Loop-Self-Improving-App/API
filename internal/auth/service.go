package auth

import (
	"context"
	"encoding/json"
	"errors"

	"loop.com/server/internal/onboarding"
	platformerrors "loop.com/server/internal/platform/errors"
	userModel "loop.com/server/internal/user"
)

type userFinder interface {
	FindFromOAuth(context.Context, string, string) (*userModel.User, error)
}

type accountWriter interface {
	Create(context.Context, *userModel.User) error
	CreateAuthIdentity(context.Context, *userModel.AuthIdentity) error
}

type onboardingWriter interface {
	Create(context.Context, *onboarding.Onboarding) error
}

type transactionRunner interface {
	Run(context.Context, func(accountWriter, onboardingWriter) error) error
}

type tokenIssuer interface {
	GenerateToken(uint) (string, error)
}

type Service struct {
	users        userFinder
	transactions transactionRunner
	jwt          tokenIssuer
}

func NewService(users userFinder, transactions transactionRunner, jwt tokenIssuer) *Service {
	return &Service{
		users:        users,
		transactions: transactions,
		jwt:          jwt,
	}
}

func (s *Service) Authenticate(
	ctx context.Context,
	identity userModel.AuthIdentity,
	user userModel.User,
) (string, error) {

	existing, err := s.users.FindFromOAuth(ctx, identity.Provider, identity.ProviderUserID)

	if err == nil {
		return s.jwt.GenerateToken(existing.ID)
	}

	// Only an unknown identity is a new user; any other error is a failed lookup.
	if !errors.Is(err, platformerrors.UserNotFound) {
		return "", err
	}

	err = s.transactions.Run(ctx, func(
		users accountWriter,
		onboardings onboardingWriter,
	) error {
		if err := users.Create(ctx, &user); err != nil {
			return err
		}

		identity.UserID = user.ID

		if err := users.CreateAuthIdentity(ctx, &identity); err != nil {
			return err
		}

		record := onboarding.Onboarding{
			UserID:  user.ID,
			Answers: make(map[string]json.RawMessage),
		}

		if err := onboardings.Create(ctx, &record); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return "", err
	}

	return s.jwt.GenerateToken(user.ID)
}
