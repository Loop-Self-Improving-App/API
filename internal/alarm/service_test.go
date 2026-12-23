package alarm_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
)

type alarmRepositoryStub struct {
	find    func(context.Context, uint) ([]alarm.Alarm, error)
	replace func(context.Context, uint, []alarm.Alarm) error
}

func (r alarmRepositoryStub) FindByUserID(ctx context.Context, userID uint) ([]alarm.Alarm, error) {
	return r.find(ctx, userID)
}

func (r alarmRepositoryStub) Replace(ctx context.Context, userID uint, alarms []alarm.Alarm) error {
	return r.replace(ctx, userID, alarms)
}

func TestAlarmServiceListsTheUsersAlarms(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := []alarm.Alarm{{ID: idA}, {ID: idB}}
	service := alarm.NewService(
		alarmRepositoryStub{
			find: func(received context.Context, userID uint) ([]alarm.Alarm, error) {

				require.Same(t, ctx, received)
				require.Equal(t, uint(42), userID)

				return want, nil
			},
		},
	)

	got, err := service.ListAlarms(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestAlarmServicePreparesEveryAlarmForTheUser(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	want := []alarm.Alarm{
		{
			ID: idA, UserID: 42, Hour: 7, Minute: 30,
			IsRepeating: true, RepeatDays: []alarm.Weekday{alarm.Monday, alarm.Friday},
			Label: "Gym", Sound: alarm.SoundBirds, SnoozeEnabled: true, IsEnabled: true,
		},
		// No repeat days means a one-off alarm.
		{ID: idB, UserID: 42, Hour: 23, Minute: 59, RepeatDays: []alarm.Weekday{}, Sound: alarm.SoundDefault},
	}
	calls := 0
	service := alarm.NewService(alarmRepositoryStub{replace: func(received context.Context, userID uint, alarms []alarm.Alarm) error {
		calls++
		require.Same(t, ctx, received)
		require.Equal(t, uint(42), userID)
		require.Equal(t, want, alarms)

		return nil
	}})

	got, err := service.SyncAlarms(ctx, 42, alarm.SyncRequest{Alarms: []alarm.AlarmRequest{
		{
			ID: idA, Hour: 7, Minute: 30, RepeatDays: []alarm.Weekday{alarm.Monday, alarm.Friday},
			Label: "Gym", Sound: alarm.SoundBirds, SnoozeEnabled: true, IsEnabled: true,
		},
		{ID: idB, Hour: 23, Minute: 59, RepeatDays: []alarm.Weekday{}, Sound: alarm.SoundDefault},
	}})
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, 1, calls)
}

func TestAlarmServiceClearsTheBackupForAnEmptyList(t *testing.T) {
	calls := 0
	service := alarm.NewService(alarmRepositoryStub{replace: func(_ context.Context, _ uint, alarms []alarm.Alarm) error {
		calls++
		require.Empty(t, alarms)

		return nil
	}})

	got, err := service.SyncAlarms(context.Background(), 42, alarm.SyncRequest{Alarms: []alarm.AlarmRequest{}})
	require.NoError(t, err)
	require.NotNil(t, got, "the response must be [], never null")
	require.Empty(t, got)
	require.Equal(t, 1, calls, "an empty list must still reach the repository")
}

func TestAlarmServicePropagatesRepositoryFailures(t *testing.T) {
	failure := errors.New("repository unavailable")
	service := alarm.NewService(alarmRepositoryStub{
		find:    func(context.Context, uint) ([]alarm.Alarm, error) { return nil, failure },
		replace: func(context.Context, uint, []alarm.Alarm) error { return failure },
	})

	_, err := service.ListAlarms(context.Background(), 42)
	require.ErrorIs(t, err, failure)

	alarms, err := service.SyncAlarms(context.Background(), 42, alarm.SyncRequest{Alarms: []alarm.AlarmRequest{{ID: idA}}})
	require.ErrorIs(t, err, failure)
	require.Nil(t, alarms, "a failed sync must not look saved")
}
