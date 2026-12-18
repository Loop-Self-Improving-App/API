package onboarding

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"
	platformerrors "loop.com/server/internal/platform/errors"
)

var ErrAlreadyCompleted = platformerrors.OnboardingCompleted

type Repository struct {
	db     *gorm.DB
	logger *slog.Logger
}

func NewRepository(db *gorm.DB, logger *slog.Logger) *Repository {
	return &Repository{
		db:     db,
		logger: logger,
	}
}

func (r *Repository) Create(ctx context.Context, onboarding *Onboarding) error {
	return r.db.WithContext(ctx).Create(onboarding).Error
}

func (r *Repository) Update(
	ctx context.Context,
	userID uint,
	answers map[string]json.RawMessage,
	currentStep int,
) error {
	result := r.db.WithContext(ctx).
		Model(&Onboarding{}).
		Where("user_id = ? AND completed_at IS NULL", userID).
		Select("Answers", "CurrentStep", "UpdatedAt").
		Updates(&Onboarding{
			Answers:     answers,
			CurrentStep: currentStep,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		if _, err := r.findByUserID(ctx, userID); err != nil {
			return err
		}
		return ErrAlreadyCompleted
	}

	return nil
}

func (r *Repository) Complete(
	ctx context.Context,
	userID uint,
	answers map[string]json.RawMessage,
	currentStep int,
) error {
	now := time.Now().UTC()
	result := r.db.WithContext(ctx).
		Model(&Onboarding{}).
		Where("user_id = ? AND completed_at IS NULL", userID).
		Where("EXISTS (SELECT 1 FROM users WHERE users.id = onboardings.user_id AND users.morning_window_min IN (30, 45, 60))").
		Select("Answers", "CurrentStep", "CompletedAt", "UpdatedAt").
		Updates(&Onboarding{
			Answers:     answers,
			CurrentStep: currentStep,
			CompletedAt: &now,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		existing, err := r.findByUserID(ctx, userID)
		if err != nil {
			return err
		}
		if existing.CompletedAt == nil {
			return platformerrors.MorningWindowRequired
		}
		return nil
	}

	return nil
}

func (r *Repository) findByUserID(ctx context.Context, userID uint) (*Onboarding, error) {
	var existing Onboarding
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, platformerrors.OnboardingNotFound
	}
	if err != nil {
		return nil, err
	}
	return &existing, nil
}
