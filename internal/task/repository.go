package task

import (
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

func (r *Repository) GetAll() ([]Task, error) {
	var tasks []Task

	if err := r.db.Order("sort_order asc").Find(&tasks).Error; err != nil {
		return nil, err
	}

	return tasks, nil
}
