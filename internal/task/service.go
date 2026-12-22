package task

import (
	"context"
	"time"

	platformerrors "loop.com/server/internal/platform/errors"
)

type taskRepository interface {
	GetAll(context.Context) ([]Task, error)
	GetPool(context.Context, uint) ([]Task, error)
	UpdatePool(context.Context, uint, []UserTaskSelection) ([]Task, error)
}

type Service struct {
	repo taskRepository
}

func NewService(repo taskRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) GetAll(ctx context.Context) ([]Task, error) {
	return s.repo.GetAll(ctx)
}

func (s *Service) GetPool(ctx context.Context, userID uint) ([]Task, error) {
	return s.repo.GetPool(ctx, userID)
}

func (s *Service) UpdatePool(ctx context.Context, userID uint, taskIDs []uint) ([]Task, error) {

	if len(taskIDs) == 0 {
		return nil, platformerrors.EmptyTaskPool
	}

	selections := make([]UserTaskSelection, 0, len(taskIDs))
	seen := make(map[uint]bool, len(taskIDs))
	now := time.Now().UTC()

	for _, taskID := range taskIDs {
		if seen[taskID] {
			continue
		}
		seen[taskID] = true
		selections = append(selections, UserTaskSelection{
			UserID:     userID,
			TaskID:     taskID,
			IsEnabled:  true,
			SelectedAt: now,
		})
	}

	return s.repo.UpdatePool(ctx, userID, selections)
}
