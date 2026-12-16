package onboarding_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
)

type onboardingRepositoryStub struct {
	update   func(context.Context, uint, map[string]json.RawMessage, int) error
	complete func(context.Context, uint, map[string]json.RawMessage, int) error
}

func (r onboardingRepositoryStub) Update(ctx context.Context, userID uint, answers map[string]json.RawMessage, step int) error {
	return r.update(ctx, userID, answers, step)
}

func (r onboardingRepositoryStub) Complete(ctx context.Context, userID uint, answers map[string]json.RawMessage, step int) error {
	return r.complete(ctx, userID, answers, step)
}

func TestOnboardingServicePassesUserAnswersAndStepToTheRequestedOperation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, operation := range []string{"update", "complete"} {
		t.Run(operation, func(t *testing.T) {
			for _, data := range []onboarding.OnboardingRequest{
				{CurrentStep: 3, Answers: map[string]json.RawMessage{"goal": json.RawMessage(`"sleep better"`)}},
				{Answers: map[string]json.RawMessage{}},
			} {
				calls := 0
				save := func(received context.Context, userID uint, answers map[string]json.RawMessage, step int) error {
					calls++
					require.Same(t, ctx, received)
					require.Equal(t, uint(42), userID)
					require.Equal(t, data.Answers, answers)
					require.Equal(t, data.CurrentStep, step)

					return nil
				}
				repo := onboardingRepositoryStub{}
				if operation == "update" {
					repo.update = save
				} else {
					repo.complete = save
				}
				service := onboarding.NewService(repo)
				var err error
				if operation == "update" {
					err = service.UpdateOnboarding(ctx, 42, data)
				} else {
					err = service.CompleteOnboarding(ctx, 42, data)
				}
				require.NoError(t, err)
				require.Equal(t, 1, calls)
			}
		})
	}
}

func TestOnboardingServicePropagatesRepositoryFailures(t *testing.T) {
	failure := errors.New("could not save onboarding")
	save := func(context.Context, uint, map[string]json.RawMessage, int) error { return failure }
	service := onboarding.NewService(onboardingRepositoryStub{update: save, complete: save})
	require.ErrorIs(t, service.UpdateOnboarding(context.Background(), 42, onboarding.OnboardingRequest{}), failure)
	require.ErrorIs(t, service.CompleteOnboarding(context.Background(), 42, onboarding.OnboardingRequest{}), failure)
}
