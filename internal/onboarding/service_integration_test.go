package onboarding_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/onboarding"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func TestOnboardingServiceSavesDraftCompletesAndPreservesOtherUsers(t *testing.T) {
	db, _, _ := testutil.AuthFixture(t)
	accounts := []user.User{{Email: "onboarding-a@example.com"}, {Email: "onboarding-b@example.com"}}
	require.NoError(t, db.Create(&accounts).Error)

	records := []onboarding.Onboarding{
		{UserID: accounts[0].ID},
		{UserID: accounts[1].ID, CurrentStep: 2, Answers: map[string]json.RawMessage{"goal": json.RawMessage(`"existing"`)}},
	}
	require.NoError(t, db.Create(&records).Error)

	var originalOther onboarding.Onboarding
	require.NoError(t, db.Where("user_id = ?", accounts[1].ID).First(&originalOther).Error)

	service := onboarding.NewService(onboarding.NewRepository(db, slog.Default()))
	ctx := context.Background()
	draft := onboarding.OnboardingRequest{CurrentStep: 3, Answers: map[string]json.RawMessage{"goal": json.RawMessage(`"sleep better"`)}}
	require.NoError(t, service.UpdateOnboarding(ctx, accounts[0].ID, draft))

	var saved onboarding.Onboarding
	require.NoError(t, db.Where("user_id = ?", accounts[0].ID).First(&saved).Error)
	require.Equal(t, draft.Answers, saved.Answers)
	require.Equal(t, 3, saved.CurrentStep)
	require.Nil(t, saved.CompletedAt)

	// Saving zero values must clear the previous answers and current step.
	require.NoError(t, service.UpdateOnboarding(ctx, accounts[0].ID, onboarding.OnboardingRequest{Answers: map[string]json.RawMessage{}}))
	require.NoError(t, db.First(&saved, saved.ID).Error)
	require.Empty(t, saved.Answers)
	require.Zero(t, saved.CurrentStep)

	require.ErrorIs(t, service.CompleteOnboarding(ctx, accounts[0].ID, draft), platformerrors.MorningWindowRequired)
	require.NoError(t, db.First(&saved, saved.ID).Error)
	require.Nil(t, saved.CompletedAt)
	require.NoError(t, db.Model(&accounts[0]).Update("morning_window_min", 45).Error)
	require.NoError(t, service.CompleteOnboarding(ctx, accounts[0].ID, draft))

	var completed onboarding.Onboarding
	require.NoError(t, db.First(&completed, saved.ID).Error)
	require.NotNil(t, completed.CompletedAt)
	require.Equal(t, draft.Answers, completed.Answers)
	// A retry cannot overwrite the original completion or answers.
	require.NoError(t, service.CompleteOnboarding(ctx, accounts[0].ID, onboarding.OnboardingRequest{CurrentStep: 99}))
	require.ErrorIs(t, service.UpdateOnboarding(ctx, accounts[0].ID, draft), platformerrors.OnboardingCompleted)

	var afterRetry onboarding.Onboarding
	require.NoError(t, db.First(&afterRetry, saved.ID).Error)
	require.Equal(t, completed, afterRetry)

	var other onboarding.Onboarding
	require.NoError(t, db.First(&other, originalOther.ID).Error)
	require.Equal(t, originalOther, other)

	require.ErrorIs(t, service.UpdateOnboarding(ctx, 999999, draft), platformerrors.OnboardingNotFound)
	require.ErrorIs(t, service.CompleteOnboarding(ctx, 999999, draft), platformerrors.OnboardingNotFound)
}

func TestOnboardingServicePropagatesCanceledRequestsAndDatabaseFailures(t *testing.T) {
	db, _, _ := testutil.AuthFixture(t)
	service := onboarding.NewService(onboarding.NewRepository(db, slog.Default()))
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	data := onboarding.OnboardingRequest{}
	require.ErrorIs(t, service.UpdateOnboarding(canceled, 1, data), context.Canceled)
	require.ErrorIs(t, service.CompleteOnboarding(canceled, 1, data), context.Canceled)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
	require.Error(t, service.UpdateOnboarding(context.Background(), 1, data))
	require.Error(t, service.CompleteOnboarding(context.Background(), 1, data))
}
