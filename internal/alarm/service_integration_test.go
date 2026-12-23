package alarm_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func newAlarmService(t *testing.T) (*gorm.DB, *alarm.Service, []user.User) {
	t.Helper()
	db, _, _ := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&alarm.Alarm{}))

	accounts := []user.User{{Email: "alarm-a@example.com"}, {Email: "alarm-b@example.com"}}
	require.NoError(t, db.Create(&accounts).Error)

	return db, alarm.NewService(alarm.NewRepository(db, slog.Default())), accounts
}

func syncRequest(alarms ...alarm.AlarmRequest) alarm.SyncRequest {
	return alarm.SyncRequest{Alarms: alarms}
}

func alarmRequest(id string, hour int) alarm.AlarmRequest {
	return alarm.AlarmRequest{ID: id, Hour: hour, RepeatDays: []alarm.Weekday{}, Sound: alarm.SoundDefault, IsEnabled: true}
}

func alarmIDs(t *testing.T, service *alarm.Service, userID uint) []string {
	t.Helper()
	alarms, err := service.ListAlarms(context.Background(), userID)
	require.NoError(t, err)

	ids := make([]string, len(alarms))
	for i, a := range alarms {
		ids[i] = a.ID
	}
	return ids
}

func TestAlarmServiceReplacesTheBackupAndPreservesOwnership(t *testing.T) {
	_, service, accounts := newAlarmService(t)
	ctx := context.Background()
	a, b := accounts[0].ID, accounts[1].ID

	stored, err := service.ListAlarms(ctx, a)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Empty(t, stored)

	_, err = service.SyncAlarms(ctx, b, syncRequest(alarmRequest(idB, 6)))
	require.NoError(t, err)
	_, err = service.SyncAlarms(ctx, a, syncRequest(alarmRequest(idA, 9)))
	require.NoError(t, err)

	// A is edited and C is new; the list comes back earliest first.
	edited := alarm.AlarmRequest{
		ID: idA, Hour: 8, Minute: 15, RepeatDays: []alarm.Weekday{alarm.Tuesday},
		Label: "Work", Sound: alarm.SoundRadar, SnoozeEnabled: true,
	}
	synced, err := service.SyncAlarms(ctx, a, syncRequest(edited, alarmRequest(idC, 5)))
	require.NoError(t, err)
	require.Len(t, synced, 2)
	require.False(t, synced[0].CreatedAt.IsZero(), "the response contains the saved rows")

	stored, err = service.ListAlarms(ctx, a)
	require.NoError(t, err)
	require.Len(t, stored, 2)
	require.Equal(t, idC, stored[0].ID)
	require.Equal(t, idA, stored[1].ID)
	require.Equal(t, a, stored[1].UserID)
	require.Equal(t, 8, stored[1].Hour)
	require.Equal(t, 15, stored[1].Minute)
	require.True(t, stored[1].IsRepeating)
	require.Equal(t, edited.RepeatDays, stored[1].RepeatDays)
	require.Equal(t, "Work", stored[1].Label)
	require.Equal(t, alarm.SoundRadar, stored[1].Sound)
	require.True(t, stored[1].SnoozeEnabled)
	require.False(t, stored[1].IsEnabled)

	_, err = service.SyncAlarms(ctx, a, syncRequest())
	require.NoError(t, err)
	require.Empty(t, alarmIDs(t, service, a))
	require.Equal(t, []string{idB}, alarmIDs(t, service, b), "another user's backup must not change")
}

func TestAlarmServiceKeepsTheBackupWhenSavingFails(t *testing.T) {
	_, service, accounts := newAlarmService(t)
	ctx := context.Background()
	a, b := accounts[0].ID, accounts[1].ID

	_, err := service.SyncAlarms(ctx, a, syncRequest(alarmRequest(idA, 7)))
	require.NoError(t, err)
	_, err = service.SyncAlarms(ctx, b, syncRequest(alarmRequest(idB, 8)))
	require.NoError(t, err)

	// The ID belongs to A, so the insert fails after B's old alarms were deleted.
	_, err = service.SyncAlarms(ctx, b, syncRequest(alarmRequest(idC, 9), alarmRequest(idA, 3)))
	require.Error(t, err)
	require.Equal(t, []string{idB}, alarmIDs(t, service, b), "the delete must roll back")
	require.Equal(t, []string{idA}, alarmIDs(t, service, a))

	_, err = service.SyncAlarms(ctx, 999999, syncRequest(alarmRequest(idC, 9)))
	require.Error(t, err, "alarms cannot be saved for an unknown user")
}

func TestAlarmServicePropagatesCanceledRequestsAndDatabaseFailures(t *testing.T) {
	db, service, accounts := newAlarmService(t)
	userID := accounts[0].ID
	_, err := service.SyncAlarms(context.Background(), userID, syncRequest(alarmRequest(idA, 7)))
	require.NoError(t, err)

	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = service.ListAlarms(canceled, userID)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.SyncAlarms(canceled, userID, syncRequest())
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{idA}, alarmIDs(t, service, userID))

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = service.ListAlarms(context.Background(), userID)
	require.Error(t, err)

	_, err = service.SyncAlarms(context.Background(), userID, syncRequest())
	require.Error(t, err)
}
