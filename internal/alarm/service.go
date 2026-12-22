package alarm

import "context"

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) ListAlarms(ctx context.Context, userID uint) ([]Alarm, error) {
	return s.repo.FindByUserID(ctx, userID)
}

func (s *Service) GetAlarm(ctx context.Context, userID, alarmID uint) (*Alarm, error) {
	return s.repo.FindByID(ctx, userID, alarmID)
}

func (s *Service) CreateAlarm(ctx context.Context, userID uint, data AlarmRequest) (*Alarm, error) {
	if data.RepeatDays == nil {
		data.RepeatDays = []Weekday{}
	}

	alarm := Alarm{
		UserID:        userID,
		Hour:          data.Hour,
		Minute:        data.Minute,
		IsRepeating:   len(data.RepeatDays) > 0,
		RepeatDays:    data.RepeatDays,
		Label:         data.Label,
		Sound:         data.Sound,
		IsEnabled:     data.IsEnabled,
		SnoozeEnabled: data.SnoozeEnabled,
	}

	if err := s.repo.Create(ctx, &alarm); err != nil {
		return nil, err
	}

	return &alarm, nil
}

func (s *Service) UpdateAlarm(ctx context.Context, userID, alarmID uint, data AlarmRequest) (*Alarm, error) {
	if data.RepeatDays == nil {
		data.RepeatDays = []Weekday{}
	}

	alarm := Alarm{
		ID:            alarmID,
		UserID:        userID,
		Hour:          data.Hour,
		Minute:        data.Minute,
		IsRepeating:   len(data.RepeatDays) > 0,
		RepeatDays:    data.RepeatDays,
		Label:         data.Label,
		Sound:         data.Sound,
		SnoozeEnabled: data.SnoozeEnabled,
		IsEnabled:     data.IsEnabled,
	}

	if err := s.repo.Update(ctx, &alarm); err != nil {
		return nil, err
	}

	// Re-read so the response includes CreatedAt and the stored values.
	return s.repo.FindByID(ctx, userID, alarmID)
}

func (s *Service) DeleteAlarm(ctx context.Context, userID, alarmID uint) error {
	return s.repo.Delete(ctx, userID, alarmID)
}

func (s *Service) DisableAllAlarms(ctx context.Context, userID uint) error {
	return s.repo.DisableAll(ctx, userID)
}
