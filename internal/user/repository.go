package user

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	platformerrors "loop.com/server/internal/platform/errors"
)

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

func (r *Repository) Create(
	ctx context.Context,
	user *User,
) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *Repository) CreateAuthIdentity(
	ctx context.Context,
	identity *AuthIdentity,
) error {
	return r.db.WithContext(ctx).Create(identity).Error
}

func (r *Repository) FindAuthIdentity(
	ctx context.Context,
	provider string,
	providerUserID string,
) (*AuthIdentity, error) {
	var identity AuthIdentity

	err := r.db.WithContext(ctx).
		Preload("User").
		Where("provider = ? AND provider_user_id = ?", provider, providerUserID).
		First(&identity).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, platformerrors.UserNotFound
	}

	if err != nil {
		return nil, err
	}

	return &identity, nil
}

func (r *Repository) FindById(ctx context.Context, id uint) (*User, error) {
	var user User

	err := r.db.WithContext(ctx).Where("id = ?", id).First(&user).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, platformerrors.UserNotFound
	}

	if err != nil {
		return nil, err
	}

	return &user, nil
}

func (r *Repository) HasCompletedOnboarding(ctx context.Context, userID uint) (bool, error) {
	var count int64

	err := r.db.WithContext(ctx).
		Table("onboardings").
		Where("user_id = ? AND completed_at IS NOT NULL", userID).
		Count(&count).
		Error

	return count > 0, err
}

func (r *Repository) Update(ctx context.Context, userID uint, data UpdateUserRequest) (*User, error) {
	var account User

	result := r.db.WithContext(ctx).
		Model(&account).
		Clauses(clause.Returning{}).
		Where("id = ?", userID).
		Updates(data)

	if result.Error != nil {
		return nil, result.Error
	}

	if result.RowsAffected == 0 {
		return nil, platformerrors.UserNotFound
	}

	return &account, nil
}

// Delete removes the account. The database cascades to everything the user owns.
func (r *Repository) Delete(ctx context.Context, userID uint) error {
	result := r.db.WithContext(ctx).Delete(&User{}, userID)

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return platformerrors.UserNotFound
	}

	return nil
}
