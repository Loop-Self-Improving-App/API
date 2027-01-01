package task

import (
	"context"
	"errors"
	"log/slog"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/user"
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

func (r *Repository) GetAll(ctx context.Context) ([]Task, error) {
	var tasks []Task

	if err := r.db.WithContext(ctx).Order("sort_order asc").Find(&tasks).Error; err != nil {
		return nil, err
	}

	return tasks, nil
}

var (
	ErrInvalidPoolTasks = platformerrors.InvalidPoolTasks
	ErrPoolUserNotFound = platformerrors.PoolUserNotFound
)

func (r *Repository) GetPool(ctx context.Context, userID uint) ([]Task, error) {
	return findPool(r.db.WithContext(ctx), userID)
}

func findPool(db *gorm.DB, userID uint) ([]Task, error) {
	tasks := []Task{}
	err := db.Model(&Task{}).
		Select("tasks.*").
		Joins("JOIN user_task_selections ON user_task_selections.task_id = tasks.id").
		Where("user_task_selections.user_id = ? AND user_task_selections.is_enabled = ?", userID, true).
		Order("tasks.sort_order, tasks.id").
		Find(&tasks).Error
	return tasks, err
}

// UpdatePool persists a selection already validated and prepared by the service.
func (r *Repository) UpdatePool(ctx context.Context, userID uint, selections []UserTaskSelection) ([]Task, error) {
	var tasks []Task
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPoolOwner(tx, userID); err != nil {
			return err
		}
		if err := replacePoolSelections(tx, userID, selections); err != nil {
			return err
		}

		var err error
		tasks, err = findPool(tx, userID)
		return err
	})
	return tasks, err
}

func lockPoolOwner(db *gorm.DB, userID uint) error {
	// Concurrent saves for the same user must wait for the current save to finish.
	var account user.User
	
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrPoolUserNotFound
	}
	return err
}

func replacePoolSelections(db *gorm.DB, userID uint, selections []UserTaskSelection) error {
	if err := db.Where("user_id = ?", userID).Delete(&UserTaskSelection{}).Error; err != nil {
		return err
	}

	err := db.Create(&selections).Error
	if err == nil {
		return nil
	}
	// Convert the database's missing-task error into the application's error kind.
	if translator, ok := db.Dialector.(gorm.ErrorTranslator); ok && errors.Is(translator.Translate(err), gorm.ErrForeignKeyViolated) {
		return ErrInvalidPoolTasks
	}
	return err
}
