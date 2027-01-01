package alarm_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

const (
	idA = "11111111-1111-4111-8111-111111111111"
	idB = "22222222-2222-4222-8222-222222222222"
	idC = "33333333-3333-4333-8333-333333333333"

	noAlarms = `{"alarms":[]}`
)

// newAlarmAPI returns the alarm API on a real database, and a token for two users.
func newAlarmAPI(t *testing.T) (api *testutil.API, tokenA, tokenB string) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&alarm.Alarm{}))

	users := []user.User{{Email: "a@example.com"}, {Email: "b@example.com"}}
	require.NoError(t, db.Create(&users).Error)

	tokenA, err := jwt.GenerateToken(users[0].ID)
	require.NoError(t, err)

	tokenB, err = jwt.GenerateToken(users[1].ID)
	require.NoError(t, err)

	handler := alarm.NewHandler(alarm.NewService(alarm.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	
	router.Route("/api/v1", func(r chi.Router) {
		alarm.RegisterRoutes(r, handler, jwt)
	})

	return testutil.NewAPI(t, db, router), tokenA, tokenB
}

func newAlarm(id string, hour int) alarm.AlarmRequest {
	return alarm.AlarmRequest{ID: id, Hour: hour, RepeatDays: []alarm.Weekday{}, Sound: alarm.SoundDefault}
}

func syncBody(t *testing.T, alarms ...alarm.AlarmRequest) string {
	t.Helper()

	body, err := json.Marshal(alarm.SyncRequest{Alarms: alarms})
	require.NoError(t, err)
	return string(body)
}

func syncAlarms(t *testing.T, api *testutil.API, token string, alarms ...alarm.AlarmRequest) {
	t.Helper()

	response := api.Do(http.MethodPut, "/alarms", token, syncBody(t, alarms...))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
}

func listAlarms(t *testing.T, api *testutil.API, token string) []alarm.Alarm {
	t.Helper()

	response := api.Do(http.MethodGet, "/alarms", token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	return testutil.DecodeData[[]alarm.Alarm](t, response)
}

func TestSyncSavesAllFields(t *testing.T) {
	api, token, _ := newAlarmAPI(t)

	sent := alarm.AlarmRequest{
		ID:            "C70ED2EB-5B03-4C4A-9A7F-ADCB5B90E425", // iOS sends uppercase IDs.
		Hour:          7,
		Minute:        30,
		RepeatDays:    []alarm.Weekday{alarm.Monday, alarm.Friday},
		Label:         "Gym",
		Sound:         alarm.SoundBirds,
		SnoozeEnabled: true,
		IsEnabled:     false,
	}
	syncAlarms(t, api, token, sent)

	saved := listAlarms(t, api, token)
	
	require.Len(t, saved, 1)
	require.Equal(t, strings.ToLower(sent.ID), saved[0].ID)
	require.Equal(t, sent.Hour, saved[0].Hour)
	require.Equal(t, sent.Minute, saved[0].Minute)
	require.Equal(t, sent.RepeatDays, saved[0].RepeatDays)
	require.True(t, saved[0].IsRepeating)
	require.Equal(t, sent.Label, saved[0].Label)
	require.Equal(t, sent.Sound, saved[0].Sound)
	require.True(t, saved[0].SnoozeEnabled)
	require.False(t, saved[0].IsEnabled)
}

func TestSyncReplacesAlarms(t *testing.T) {
	api, token, _ := newAlarmAPI(t)

	syncAlarms(t, api, token, newAlarm(idA, 9), newAlarm(idB, 6))
	// A is edited, B is deleted and C is new.
	syncAlarms(t, api, token, newAlarm(idA, 8), newAlarm(idC, 7))

	saved := listAlarms(t, api, token)
	require.Len(t, saved, 2)
	require.Equal(t, idC, saved[0].ID, "earliest alarm comes first")
	require.Equal(t, idA, saved[1].ID)
	require.Equal(t, 8, saved[1].Hour)
}

func TestSyncEmptyClearsAlarms(t *testing.T) {
	api, token, _ := newAlarmAPI(t)
	syncAlarms(t, api, token, newAlarm(idA, 7))

	// The app expects [], never null.
	response := api.Do(http.MethodPut, "/alarms", token, noAlarms)
	require.JSONEq(t, `{"data":[]}`, response.Body.String())

	response = api.Do(http.MethodGet, "/alarms", token, "")
	require.JSONEq(t, `{"data":[]}`, response.Body.String())
}

func TestSyncKeepsUsersSeparate(t *testing.T) {
	api, tokenA, tokenB := newAlarmAPI(t)
	syncAlarms(t, api, tokenA, newAlarm(idA, 7))
	syncAlarms(t, api, tokenB, newAlarm(idB, 8))

	response := api.Do(http.MethodPut, "/alarms", tokenB, noAlarms)
	require.Equal(t, http.StatusOK, response.Code)

	require.Empty(t, listAlarms(t, api, tokenB))
	require.Len(t, listAlarms(t, api, tokenA), 1)
}

func TestFailedSyncKeepsAlarms(t *testing.T) {
	api, tokenA, tokenB := newAlarmAPI(t)
	syncAlarms(t, api, tokenA, newAlarm(idA, 7))
	syncAlarms(t, api, tokenB, newAlarm(idB, 8))

	// Saving fails because idA already belongs to user A.
	response := api.Do(http.MethodPut, "/alarms", tokenB, syncBody(t, newAlarm(idC, 9), newAlarm(idA, 3)))
	require.Equal(t, http.StatusInternalServerError, response.Code)

	savedB := listAlarms(t, api, tokenB)
	require.Len(t, savedB, 1)
	require.Equal(t, idB, savedB[0].ID)

	savedA := listAlarms(t, api, tokenA)
	require.Len(t, savedA, 1)
	require.Equal(t, 7, savedA[0].Hour)
}

func TestAlarmsRequireLogin(t *testing.T) {
	api, _, _ := newAlarmAPI(t)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		response := api.Do(method, "/alarms", "", noAlarms)
		require.Equal(t, http.StatusUnauthorized, response.Code, method)
	}
}

func TestAlarmsDatabaseDown(t *testing.T) {
	api, token, _ := newAlarmAPI(t)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		response := api.Do(method, "/alarms", token, noAlarms)
		require.Equal(t, http.StatusInternalServerError, response.Code, method)
		require.Equal(t, "alarm_failed", testutil.DecodeError(t, response).Code)
	}
}

func TestSyncRejectsBadInput(t *testing.T) {
	// Each case starts from a valid alarm and breaks one thing.
	broken := func(change func(*alarm.AlarmRequest)) []alarm.AlarmRequest {
		a := newAlarm(idA, 7)
		change(&a)
		return []alarm.AlarmRequest{a}
	}

	tests := []struct {
		name   string
		alarms []alarm.AlarmRequest
		want   string
	}{
		{"missing list", nil, "alarms failed on required"},
		{"too many alarms", make([]alarm.AlarmRequest, 51), "alarms failed on max"},
		{"duplicate IDs", []alarm.AlarmRequest{newAlarm(idA, 7), newAlarm(idA, 8)}, "alarms failed on unique"},
		{"bad ID", broken(func(a *alarm.AlarmRequest) { a.ID = "123" }), "id failed on"},
		{"bad hour", broken(func(a *alarm.AlarmRequest) { a.Hour = 24 }), "hour failed on"},
		{"bad minute", broken(func(a *alarm.AlarmRequest) { a.Minute = 60 }), "minute failed on"},
		{"bad weekday", broken(func(a *alarm.AlarmRequest) { a.RepeatDays = []alarm.Weekday{"funday"} }), "repeatDays[0] failed on"},
		{"long label", broken(func(a *alarm.AlarmRequest) { a.Label = strings.Repeat("x", 65) }), "label failed on"},
		{"bad sound", broken(func(a *alarm.AlarmRequest) { a.Sound = "loud" }), "sound failed on"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/alarms", strings.NewReader(syncBody(t, tt.alarms...)))
			request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
			response := httptest.NewRecorder()

			// No service: bad input must be rejected before anything is saved.
			alarm.NewHandler(nil).SyncAlarms(response, request)

			require.Equal(t, http.StatusUnprocessableEntity, response.Code)
			require.Contains(t, testutil.DecodeError(t, response).Message, tt.want)
		})
	}
}
