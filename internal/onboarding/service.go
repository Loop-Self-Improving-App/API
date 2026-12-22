package onboarding

import (
	"context"
	"encoding/json"
)

type onboardingRepository interface {
	Update(context.Context, uint, map[string]json.RawMessage, int) error
	Complete(context.Context, uint, map[string]json.RawMessage, int) error
}

type Service struct {
	repo onboardingRepository
}

func NewService(repo onboardingRepository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) UpdateOnboarding(ctx context.Context, userID uint, data OnboardingRequest) error {
	return s.repo.Update(
		ctx,
		userID,
		data.Answers,
		data.CurrentStep,
	)
}

func (s *Service) CompleteOnboarding(ctx context.Context, userID uint, data OnboardingRequest) error {
	return s.repo.Complete(
		ctx,
		userID,
		data.Answers,
		data.CurrentStep,
	)
}
