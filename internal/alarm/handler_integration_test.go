package alarm_test

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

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

const (
	idA = "11111111-1111-4111-8111-111111111111"
	idB = "22222222-2222-4222-8222-222222222222"
	idC = "33333333-3333-4333-8333-333333333333"
)

func alarmBody(id string, hour, minute int) string {
	return fmt.Sprintf(`{"id":%q,"hour":%d,"minute":%d,"repeatDays":[],"label":"","sound":"default","snoozeEnabled":true,"isEnabled":true}`, id, hour, minute)
}

func syncBody(alarms ...string) string {
	return `{"alarms":[` + strings.Join(alarms, ",") + `]}`
}

func syncAlarms(t *testing.T, api *testutil.API, token string, alarms ...string) []alarm.Alarm {
	t.Helper()

	response := api.Do(http.MethodPut, "/alarms", token, syncBody(alarms...))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	return testutil.DecodeData[[]alarm.Alarm](t, response)
}

func listAlarms(t *testing.T, api *testutil.API, token string) []alarm.Alarm {
	t.Helper()

	response := api.Do(http.MethodGet, "/alarms", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	return testutil.DecodeData[[]alarm.Alarm](t, response)
}

func TestSyncStoresEveryFieldForRestore(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	// iOS encodes UUIDs in uppercase.
	const phoneID = "C70ED2EB-5B03-4C4A-9A7F-ADCB5B90E425"
	syncAlarms(t, api, a.token, `{
		"id": "`+phoneID+`", "hour": 7, "minute": 30,
		"repeatDays": ["monday", "friday"],
		"label": "Gym", "sound": "birds", "snoozeEnabled": false, "isEnabled": false
	}`)

	stored := listAlarms(t, api, a.token)
	require.Len(t, stored, 1)
	require.True(t, strings.EqualFold(phoneID, stored[0].ID))
	require.Equal(t, 7, stored[0].Hour)
	require.Equal(t, 30, stored[0].Minute)
	require.True(t, stored[0].IsRepeating, "isRepeating comes from repeatDays")
	require.Equal(t, []alarm.Weekday{alarm.Monday, alarm.Friday}, stored[0].RepeatDays)
	require.Equal(t, "Gym", stored[0].Label)
	require.Equal(t, alarm.SoundBirds, stored[0].Sound)
	require.False(t, stored[0].SnoozeEnabled, "false must be stored, not skipped")
	require.False(t, stored[0].IsEnabled, "false must be stored, not skipped")
}

func TestSyncReplacesTheWholeList(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	syncAlarms(t, api, a.token, alarmBody(idA, 9, 15), alarmBody(idB, 6, 45))
	// A is edited, B is deleted and C is new.
	syncAlarms(t, api, a.token, alarmBody(idA, 8, 0), alarmBody(idC, 6, 30))
	// Repeating the same sync changes nothing.
	syncAlarms(t, api, a.token, alarmBody(idA, 8, 0), alarmBody(idC, 6, 30))

	stored := listAlarms(t, api, a.token)
	require.Len(t, stored, 2)
	require.Equal(t, idC, stored[0].ID, "the earliest alarm comes first")
	require.Equal(t, idA, stored[1].ID)
	require.Equal(t, 8, stored[1].Hour)
}

func TestSyncWithNoAlarmsClearsTheBackup(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	syncAlarms(t, api, a.token, alarmBody(idA, 7, 0))
	require.Empty(t, syncAlarms(t, api, a.token))

	// An empty list is [], never null.
	response := api.Do(http.MethodGet, "/alarms", a.token, "")
	require.JSONEq(t, `{"data": []}`, response.Body.String())
}

func TestSyncOnlyTouchesOwnAlarms(t *testing.T) {
	api, a, b := newAlarmAPI(t)

	syncAlarms(t, api, a.token, alarmBody(idA, 7, 0))
	syncAlarms(t, api, b.token, alarmBody(idB, 8, 0))
	before := listAlarms(t, api, a.token)

	// B cannot take over A's alarm by sending its ID, and keeps its own backup.
	response := api.Do(http.MethodPut, "/alarms", b.token, syncBody(alarmBody(idC, 9, 0), alarmBody(idA, 3, 0)))
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "alarm_failed", testutil.DecodeError(t, response).Code)
	require.Equal(t, before, listAlarms(t, api, a.token))

	kept := listAlarms(t, api, b.token)
	require.Len(t, kept, 1, "a failed sync rolls back completely")
	require.Equal(t, idB, kept[0].ID)

	syncAlarms(t, api, b.token)
	require.Equal(t, before, listAlarms(t, api, a.token))
}

func TestRejectedSyncKeepsTheBackup(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	syncAlarms(t, api, a.token, alarmBody(idA, 7, 0))

	for _, body := range []string{`{}`, `{"alarms": null}`, syncBody(alarmBody(idB, 24, 0))} {
		response := api.Do(http.MethodPut, "/alarms", a.token, body)
		require.Equal(t, http.StatusUnprocessableEntity, response.Code, body)
	}

	stored := listAlarms(t, api, a.token)
	require.Len(t, stored, 1)
	require.Equal(t, idA, stored[0].ID)
}

func TestAlarmRoutesRequireAToken(t *testing.T) {
	api, _, _ := newAlarmAPI(t)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, token := range []string{"", "invalid"} {
			response := api.Do(method, "/alarms", token, syncBody(alarmBody(idA, 7, 0)))
			require.Equal(t, http.StatusUnauthorized, response.Code, method)
		}
	}
	require.Zero(t, testutil.Count[alarm.Alarm](api))
}

func TestDeletingAUserDeletesTheirAlarms(t *testing.T) {
	api, a, b := newAlarmAPI(t)
	syncAlarms(t, api, a.token, alarmBody(idA, 7, 0), alarmBody(idC, 8, 0))
	syncAlarms(t, api, b.token, alarmBody(idB, 9, 0))

	require.NoError(t, api.DB.Delete(&user.User{}, a.user.ID).Error)

	var remaining []alarm.Alarm
	require.NoError(t, api.DB.Find(&remaining).Error)
	require.Len(t, remaining, 1, "the foreign key cascades on user delete")
	require.Equal(t, b.user.ID, remaining[0].UserID)
}

func TestAlarmsReportDatabaseFailure(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		response := api.Do(method, "/alarms", a.token, syncBody())
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "alarm_failed", testutil.DecodeError(t, response).Code)
	}
}
