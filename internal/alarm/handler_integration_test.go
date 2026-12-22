package alarm_test

import (
	"log/slog"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

type account struct {
	user  user.User
	token string
}

func newAlarmAPI(t *testing.T) (*testutil.API, account, account) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&alarm.Alarm{}))

	users := []user.User{
		{Email: "a@example.com", Name: "User A"},
		{Email: "b@example.com", Name: "User B"},
	}
	require.NoError(t, db.Create(&users).Error)

	accounts := make([]account, len(users))
	for i, u := range users {
		token, err := jwt.GenerateToken(u.ID)
		require.NoError(t, err)

		accounts[i] = account{user: u, token: token}
	}

	handler := alarm.NewHandler(alarm.NewService(alarm.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		alarm.RegisterRoutes(r, handler, jwt)
	})

	return testutil.NewAPI(t, db, router), accounts[0], accounts[1]
}

const disableAllPath = "/alarms/disable-all"

func path(id uint) string { return "/alarms/" + strconv.FormatUint(uint64(id), 10) }

func TestAlarmLifecycle(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	// Create: the server decides isRepeating from repeatDays.
	created := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{
		"hour": 7, "minute": 30,
		"isRepeating": false,
		"repeatDays": ["monday", "friday"],
		"label": "Gym", "sound": "birds", "snoozeEnabled": true
	}`)

	
	require.NotZero(t, created.ID)
	require.Equal(t, 7, created.Hour)
	require.Equal(t, 30, created.Minute)
	require.True(t, created.IsRepeating, "isRepeating comes from repeatDays, not the client")
	require.Equal(t, []alarm.Weekday{alarm.Monday, alarm.Friday}, created.RepeatDays)
	require.Equal(t, "Gym", created.Label)
	require.Equal(t, alarm.SoundBirds, created.Sound)
	require.True(t, created.SnoozeEnabled)
	require.False(t, created.CreatedAt.IsZero())

	// Get returns what was stored.
	response := api.Do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	fetched := testutil.DecodeData[alarm.Alarm](t, response)
	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, created.RepeatDays, fetched.RepeatDays)

	// Replace with zero values: they must be written, not skipped.
	response = api.Do(http.MethodPut, path(created.ID), a.token, `{
		"hour": 6, "minute": 0,
		"repeatDays": [],
		"label": "", "sound": "default", "snoozeEnabled": false
	}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	updated := testutil.DecodeData[alarm.Alarm](t, response)
	require.Equal(t, created.ID, updated.ID, "PUT replaces the same alarm")
	require.Equal(t, 6, updated.Hour)
	require.Equal(t, 0, updated.Minute)
	require.False(t, updated.IsRepeating)
	require.Empty(t, updated.RepeatDays)
	require.Equal(t, "", updated.Label)
	require.Equal(t, alarm.SoundDefault, updated.Sound)
	require.False(t, updated.SnoozeEnabled)
	// Postgres keeps microseconds; the create response still had Go's nanoseconds.
	require.WithinDuration(t, created.CreatedAt, updated.CreatedAt, time.Millisecond, "the response includes the original CreatedAt")

	var stored alarm.Alarm
	require.NoError(t, api.DB.First(&stored, created.ID).Error)
	require.False(t, stored.SnoozeEnabled)
	require.Equal(t, "", stored.Label)
	require.Equal(t, int64(1), testutil.Count[alarm.Alarm](api), "replacing never creates a second alarm")

	// Delete, then it is gone.
	response = api.Do(http.MethodDelete, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	require.Empty(t, response.Body.String())

	response = api.Do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNotFound, response.Code)
	require.Equal(t, "alarm_not_found", testutil.DecodeError(t, response).Code)

	response = api.Do(http.MethodDelete, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNotFound, response.Code, "deleting twice reports not found")
	require.Zero(t, testutil.Count[alarm.Alarm](api))
}

func TestListReturnsOnlyOwnAlarmsSortedByTime(t *testing.T) {
	api, a, b := newAlarmAPI(t)

	// An empty list is [], never null.
	response := api.Do(http.MethodGet, "/alarms", a.token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"data": []}`, response.Body.String())

	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 9, "minute": 15, "sound": "default"}`)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 6, "minute": 45, "sound": "radar"}`)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 6, "minute": 30, "sound": "birds"}`)
	testutil.Create[alarm.Alarm](api, "/alarms", b.token, `{"hour": 5, "minute": 0, "sound": "default"}`)

	response = api.Do(http.MethodGet, "/alarms", a.token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())

	alarms := testutil.DecodeData[[]alarm.Alarm](t, response)

	times := make([]string, len(alarms))
	for i, al := range alarms {
		times[i] = strconv.Itoa(al.Hour) + ":" + strconv.Itoa(al.Minute)
	}
	require.Equal(t, []string{"6:30", "6:45", "9:15"}, times, "A sees only A's alarms, earliest first")
}

func TestAlarmsOfAnotherUserBehaveAsMissing(t *testing.T) {
	api, a, b := newAlarmAPI(t)

	owned := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 7, "minute": 0, "label": "A's alarm", "sound": "default", "snoozeEnabled": true}`)

	var before alarm.Alarm
	require.NoError(t, api.DB.First(&before, owned.ID).Error)

	tests := []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPut, `{"hour": 3, "minute": 0, "label": "hijacked", "sound": "radar"}`},
		{http.MethodDelete, ""},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			response := api.Do(tt.method, path(owned.ID), b.token, tt.body)
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.Equal(t, "alarm_not_found", testutil.DecodeError(t, response).Code)
		})
	}

	var after alarm.Alarm
	require.NoError(t, api.DB.First(&after, owned.ID).Error)
	require.Equal(t, before, after, "B's requests must not change A's alarm")
}

func TestOmittedRepeatDaysAreStoredAsAnEmptyList(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 8, "minute": 0, "isRepeating": true, "sound": "default"}`)
	require.False(t, created.IsRepeating, "no repeat days means a one-off alarm")

	response := api.Do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"repeatDays":[]`, "repeatDays is [] in JSON, never null")

	var raw string
	require.NoError(t, api.DB.Raw("SELECT repeat_days::text FROM alarms WHERE id = ?", created.ID).Scan(&raw).Error)
	require.Equal(t, "[]", raw)
}

func TestRejectedRequestsDoNotWrite(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	existing := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 7, "minute": 0, "label": "Keep", "sound": "default"}`)

	tests := []struct {
		name, method, path, body string
		status                   int
	}{
		{"create with invalid hour", http.MethodPost, "/alarms", `{"hour": 30, "minute": 0, "sound": "default"}`, http.StatusUnprocessableEntity},
		{"create with duplicate days", http.MethodPost, "/alarms", `{"hour": 7, "minute": 0, "sound": "default", "repeatDays": ["monday","monday"]}`, http.StatusUnprocessableEntity},
		{"update with invalid minute", http.MethodPut, path(existing.ID), `{"hour": 7, "minute": 99, "label": "Changed", "sound": "default"}`, http.StatusUnprocessableEntity},
		{"update of a missing alarm", http.MethodPut, "/alarms/999999", `{"hour": 7, "minute": 0, "sound": "default"}`, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := api.Do(tt.method, tt.path, a.token, tt.body)
			require.Equal(t, tt.status, response.Code, response.Body.String())
		})
	}

	require.Equal(t, int64(1), testutil.Count[alarm.Alarm](api))

	var stored alarm.Alarm
	require.NoError(t, api.DB.First(&stored, existing.ID).Error)
	require.Equal(t, "Keep", stored.Label)
}

func TestAlarmRoutesRequireAToken(t *testing.T) {
	api, _, _ := newAlarmAPI(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := api.Do(method, "/alarms", "", `{"hour": 7, "minute": 0, "sound": "default"}`)
		require.Equal(t, http.StatusUnauthorized, response.Code, method)
	}
	require.Zero(t, testutil.Count[alarm.Alarm](api))
}

func TestDeletingAUserDeletesTheirAlarms(t *testing.T) {
	api, a, b := newAlarmAPI(t)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 7, "minute": 0, "sound": "default"}`)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 8, "minute": 0, "sound": "default"}`)
	testutil.Create[alarm.Alarm](api, "/alarms", b.token, `{"hour": 9, "minute": 0, "sound": "default"}`)

	require.NoError(t, api.DB.Delete(&user.User{}, a.user.ID).Error)

	var remaining []alarm.Alarm
	require.NoError(t, api.DB.Find(&remaining).Error)
	require.Len(t, remaining, 1, "the foreign key cascades on user delete")
	require.Equal(t, b.user.ID, remaining[0].UserID)
}

func TestCreateAlarmPreservesExplicitFalseOptions(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 7, "minute": 0, "sound": "default", "snoozeEnabled": false, "isEnabled": false}`)
	require.False(t, created.SnoozeEnabled)
	require.False(t, created.IsEnabled)

	var stored alarm.Alarm
	require.NoError(t, api.DB.First(&stored, created.ID).Error)
	require.False(t, stored.SnoozeEnabled, "false must not fall back to the column default")
	require.False(t, stored.IsEnabled, "false must not fall back to the column default")
}

func TestAlarmsAreEnabledUnlessTurnedOff(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour": 7, "minute": 0, "sound": "default", "snoozeEnabled": true, "isEnabled": true}`)
	require.True(t, created.IsEnabled)

	response := api.Do(http.MethodPut, path(created.ID), a.token, `{"hour": 7, "minute": 0, "sound": "default", "isEnabled": false}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.False(t, testutil.DecodeData[alarm.Alarm](t, response).IsEnabled)
}

func TestDisableAllAlarmsPreservesSettingsAndOtherAccounts(t *testing.T) {
	api, a, b := newAlarmAPI(t)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour":7,"minute":30,"repeatDays":["monday","friday"],"label":"Gym","sound":"birds","snoozeEnabled":true,"isEnabled":true}`)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour":8,"minute":15,"label":"Work","sound":"radar","isEnabled":true}`)
	testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour":9,"minute":0,"label":"Already off","sound":"default","isEnabled":false}`)
	testutil.Create[alarm.Alarm](api, "/alarms", b.token, `{"hour":6,"minute":0,"sound":"default","isEnabled":true}`)

	var before []alarm.Alarm
	require.NoError(t, api.DB.Order("id").Find(&before).Error)

	response := api.Do(http.MethodPost, disableAllPath, a.token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	require.Empty(t, response.Body.String())

	var after []alarm.Alarm
	require.NoError(t, api.DB.Order("id").Find(&after).Error)
	require.Len(t, after, len(before), "disabling must not delete alarms")
	for i, original := range before {
		if original.UserID == a.user.ID && original.IsEnabled {
			original.IsEnabled = false
			original.UpdatedAt = after[i].UpdatedAt
		}
		require.Equal(t, original, after[i], "only enabled alarms owned by A may change")
	}

	response = api.Do(http.MethodGet, "/alarms", a.token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	owned := testutil.DecodeData[[]alarm.Alarm](t, response)
	require.Len(t, owned, 3, "disabled alarms remain visible in the list")
	for _, saved := range owned {
		require.False(t, saved.IsEnabled)
	}

	response = api.Do(http.MethodPost, disableAllPath, a.token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	var retried []alarm.Alarm
	require.NoError(t, api.DB.Order("id").Find(&retried).Error)
	require.Equal(t, after, retried, "retrying must not rewrite already-disabled alarms")
}

func TestDisableAllAlarmsWithNoOwnedAlarmsSucceeds(t *testing.T) {
	api, a, b := newAlarmAPI(t)
	other := testutil.Create[alarm.Alarm](api, "/alarms", b.token, `{"hour":7,"minute":0,"sound":"default","isEnabled":true}`)
	var before alarm.Alarm
	require.NoError(t, api.DB.First(&before, other.ID).Error)

	for range 2 {
		response := api.Do(http.MethodPost, disableAllPath, a.token, "")
		require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
		require.Empty(t, response.Body.String())
	}

	var after alarm.Alarm
	require.NoError(t, api.DB.First(&after, other.ID).Error)
	require.Equal(t, before, after)
}

func TestDisableAllAlarmsRequiresAuthentication(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	owned := testutil.Create[alarm.Alarm](api, "/alarms", a.token, `{"hour":7,"minute":0,"sound":"default","isEnabled":true}`)
	var before alarm.Alarm
	require.NoError(t, api.DB.First(&before, owned.ID).Error)

	for _, token := range []string{"", "invalid"} {
		response := api.Do(http.MethodPost, disableAllPath, token, "")
		require.Equal(t, http.StatusUnauthorized, response.Code, response.Body.String())
		require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
	}

	var after alarm.Alarm
	require.NoError(t, api.DB.First(&after, owned.ID).Error)
	require.Equal(t, before, after)
}

func TestDisableAllAlarmsReportsDatabaseFailure(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := api.Do(http.MethodPost, disableAllPath, a.token, "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	body := testutil.DecodeError(t, response)
	require.Equal(t, "alarm_failed", body.Code)
	require.Equal(t, "Could not process alarm", body.Message)
}
