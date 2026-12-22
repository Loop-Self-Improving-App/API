package alarm

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"
	platformerrors "loop.com/server/internal/platform/errors"
)

type Repository struct {
	db     *gorm.DB
	logger *slog.Logger
}

var ErrAlarmNotFound = platformerrors.AlarmNotFound

func NewRepository(db *gorm.DB, logger *slog.Logger) *Repository {
	return &Repository{
		db:     db,
		logger: logger,
	}
}

func (r *Repository) Create(ctx context.Context, alarm *Alarm) error {
	return r.db.WithContext(ctx).Create(alarm).Error
}

func (r *Repository) Update(ctx context.Context, alarm *Alarm) error {
	result := r.db.WithContext(ctx).
		Model(&Alarm{}).
		Where("id = ? AND user_id = ?", alarm.ID, alarm.UserID).
		// Select forces zero values (false, "", empty list) to be written too.
		Select("Hour", "Minute", "IsRepeating", "RepeatDays", "Label", "Sound", "SnoozeEnabled", "IsEnabled", "UpdatedAt").
		Updates(alarm)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlarmNotFound
	}

	return nil
}

func (r *Repository) Delete(ctx context.Context, userID, alarmID uint) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", alarmID, userID).
		Delete(&Alarm{})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrAlarmNotFound
	}

	return nil
}

func (r *Repository) FindByID(ctx context.Context, userID, alarmID uint) (*Alarm, error) {
	var alarm Alarm

	err := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", alarmID, userID).
		First(&alarm).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAlarmNotFound
	}
	if err != nil {
		return nil, err
	}

	return &alarm, nil
}

func (r *Repository) FindByUserID(ctx context.Context, userID uint) ([]Alarm, error) {
	alarms := []Alarm{}

	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("hour, minute, id").
		Find(&alarms).Error

	return alarms, err
}

func (r *Repository) DisableAll(ctx context.Context, userID uint) error {
	return r.db.WithContext(ctx).
		Model(&Alarm{}).
		Where("user_id = ? AND is_enabled = ?", userID, true).
		Update("is_enabled", false).Error
}
