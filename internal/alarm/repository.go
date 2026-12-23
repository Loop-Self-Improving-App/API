package alarm

import (
	"context"
	"log/slog"

	"gorm.io/gorm"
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

// Replace swaps all of the user's alarms for the given ones, or changes nothing.
func (r *Repository) Replace(ctx context.Context, userID uint, alarms []Alarm) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		
		if err := tx.Where("user_id = ?", userID).Delete(&Alarm{}).Error; err != nil {
			return err
		}

		if len(alarms) == 0 {
			return nil
		}
		return tx.Create(&alarms).Error
	})
}

func (r *Repository) FindByUserID(ctx context.Context, userID uint) ([]Alarm, error) {
	alarms := []Alarm{}

	err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("hour, minute, id").
		Find(&alarms).Error

	return alarms, err
}
