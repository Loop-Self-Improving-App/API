package alarm

import "context"

type alarmRepository interface {
	FindByUserID(ctx context.Context, userID uint) ([]Alarm, error)
	Replace(ctx context.Context, userID uint, alarms []Alarm) error
}

type Service struct {
	repo alarmRepository
}

func NewService(repo alarmRepository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) ListAlarms(ctx context.Context, userID uint) ([]Alarm, error) {
	return s.repo.FindByUserID(ctx, userID)
}

func (s *Service) SyncAlarms(ctx context.Context, userID uint, data SyncRequest) ([]Alarm, error) {
	alarms := make([]Alarm, len(data.Alarms))

	for i, alarm := range data.Alarms {
		alarms[i] = Alarm{
			ID:            alarm.ID,
			UserID:        userID,
			Hour:          alarm.Hour,
			Minute:        alarm.Minute,
			IsRepeating:   len(alarm.RepeatDays) > 0,
			RepeatDays:    alarm.RepeatDays,
			Label:         alarm.Label,
			Sound:         alarm.Sound,
			SnoozeEnabled: alarm.SnoozeEnabled,
			IsEnabled:     alarm.IsEnabled,
		}
	}

	if err := s.repo.Replace(ctx, userID, alarms); err != nil {
		return nil, err
	}

	return alarms, nil
}
