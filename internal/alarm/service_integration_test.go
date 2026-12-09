package alarm_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/httpx"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

// Integration tests: the real routes, JWT middleware, service and repository
// against a Postgres container (see testutil.AuthFixture).

type alarmAPI struct {
	t      *testing.T
	db     *gorm.DB
	router http.Handler
}

type account struct {
	user  user.User
	token string
}

func newAlarmAPI(t *testing.T) (*alarmAPI, account, account) {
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

	return &alarmAPI{t: t, db: db, router: router}, accounts[0], accounts[1]
}

func (api *alarmAPI) do(method, path, token, body string) *httptest.ResponseRecorder {
	api.t.Helper()

	request := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response := httptest.NewRecorder()
	api.router.ServeHTTP(response, request)
	return response
}

func decodeData[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()

	var envelope struct {
		Data T `json:"data"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope), response.Body.String())
	return envelope.Data
}

func decodeError(t *testing.T, response *httptest.ResponseRecorder) httpx.ErrorBody {
	t.Helper()

	var envelope httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope), response.Body.String())
	return envelope.Error
}

func (api *alarmAPI) create(token, body string) alarm.Alarm {
	api.t.Helper()

	response := api.do(http.MethodPost, "/alarms", token, body)
	require.Equal(api.t, http.StatusCreated, response.Code, response.Body.String())
	return decodeData[alarm.Alarm](api.t, response)
}

func (api *alarmAPI) count() int64 {
	api.t.Helper()

	var n int64
	require.NoError(api.t, api.db.Model(&alarm.Alarm{}).Count(&n).Error)
	return n
}

func path(id uint) string { return "/alarms/" + strconv.FormatUint(uint64(id), 10) }

func TestAlarmLifecycle(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	// Create: the server decides isRepeating from repeatDays.
	created := api.create(a.token, `{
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
	response := api.do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	fetched := decodeData[alarm.Alarm](t, response)
	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, created.RepeatDays, fetched.RepeatDays)

	// Replace with zero values: they must be written, not skipped.
	response = api.do(http.MethodPut, path(created.ID), a.token, `{
		"hour": 6, "minute": 0,
		"repeatDays": [],
		"label": "", "sound": "default", "snoozeEnabled": false
	}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	updated := decodeData[alarm.Alarm](t, response)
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
	require.NoError(t, api.db.First(&stored, created.ID).Error)
	require.False(t, stored.SnoozeEnabled)
	require.Equal(t, "", stored.Label)
	require.Equal(t, int64(1), api.count(), "replacing never creates a second alarm")

	// Delete, then it is gone.
	response = api.do(http.MethodDelete, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNoContent, response.Code, response.Body.String())
	require.Empty(t, response.Body.String())

	response = api.do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNotFound, response.Code)
	require.Equal(t, "alarm_not_found", decodeError(t, response).Code)

	response = api.do(http.MethodDelete, path(created.ID), a.token, "")
	require.Equal(t, http.StatusNotFound, response.Code, "deleting twice reports not found")
	require.Zero(t, api.count())
}

func TestListReturnsOnlyOwnAlarmsSortedByTime(t *testing.T) {
	api, a, b := newAlarmAPI(t)

	// An empty list is [], never null.
	response := api.do(http.MethodGet, "/alarms", a.token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"data": []}`, response.Body.String())

	api.create(a.token, `{"hour": 9, "minute": 15, "sound": "default"}`)
	api.create(a.token, `{"hour": 6, "minute": 45, "sound": "radar"}`)
	api.create(a.token, `{"hour": 6, "minute": 30, "sound": "birds"}`)
	api.create(b.token, `{"hour": 5, "minute": 0, "sound": "default"}`)

	response = api.do(http.MethodGet, "/alarms", a.token, "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	alarms := decodeData[[]alarm.Alarm](t, response)

	times := make([]string, len(alarms))
	for i, al := range alarms {
		times[i] = strconv.Itoa(al.Hour) + ":" + strconv.Itoa(al.Minute)
	}
	require.Equal(t, []string{"6:30", "6:45", "9:15"}, times, "A sees only A's alarms, earliest first")
}

func TestAlarmsOfAnotherUserBehaveAsMissing(t *testing.T) {
	api, a, b := newAlarmAPI(t)

	owned := api.create(a.token, `{"hour": 7, "minute": 0, "label": "A's alarm", "sound": "default", "snoozeEnabled": true}`)

	var before alarm.Alarm
	require.NoError(t, api.db.First(&before, owned.ID).Error)

	tests := []struct{ method, body string }{
		{http.MethodGet, ""},
		{http.MethodPut, `{"hour": 3, "minute": 0, "label": "hijacked", "sound": "radar"}`},
		{http.MethodDelete, ""},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			response := api.do(tt.method, path(owned.ID), b.token, tt.body)
			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.Equal(t, "alarm_not_found", decodeError(t, response).Code)
		})
	}

	var after alarm.Alarm
	require.NoError(t, api.db.First(&after, owned.ID).Error)
	require.Equal(t, before, after, "B's requests must not change A's alarm")
}

func TestOmittedRepeatDaysAreStoredAsAnEmptyList(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := api.create(a.token, `{"hour": 8, "minute": 0, "isRepeating": true, "sound": "default"}`)
	require.False(t, created.IsRepeating, "no repeat days means a one-off alarm")

	response := api.do(http.MethodGet, path(created.ID), a.token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Contains(t, response.Body.String(), `"repeatDays":[]`, "repeatDays is [] in JSON, never null")

	var raw string
	require.NoError(t, api.db.Raw("SELECT repeat_days::text FROM alarms WHERE id = ?", created.ID).Scan(&raw).Error)
	require.Equal(t, "[]", raw)
}

func TestRejectedRequestsDoNotWrite(t *testing.T) {
	api, a, _ := newAlarmAPI(t)
	existing := api.create(a.token, `{"hour": 7, "minute": 0, "label": "Keep", "sound": "default"}`)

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
			response := api.do(tt.method, tt.path, a.token, tt.body)
			require.Equal(t, tt.status, response.Code, response.Body.String())
		})
	}

	require.Equal(t, int64(1), api.count())
	var stored alarm.Alarm
	require.NoError(t, api.db.First(&stored, existing.ID).Error)
	require.Equal(t, "Keep", stored.Label)
}

func TestAlarmRoutesRequireAToken(t *testing.T) {
	api, _, _ := newAlarmAPI(t)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := api.do(method, "/alarms", "", `{"hour": 7, "minute": 0, "sound": "default"}`)
		require.Equal(t, http.StatusUnauthorized, response.Code, method)
	}
	require.Zero(t, api.count())
}

func TestDeletingAUserDeletesTheirAlarms(t *testing.T) {
	api, a, b := newAlarmAPI(t)
	api.create(a.token, `{"hour": 7, "minute": 0, "sound": "default"}`)
	api.create(a.token, `{"hour": 8, "minute": 0, "sound": "default"}`)
	api.create(b.token, `{"hour": 9, "minute": 0, "sound": "default"}`)

	require.NoError(t, api.db.Delete(&user.User{}, a.user.ID).Error)

	var remaining []alarm.Alarm
	require.NoError(t, api.db.Find(&remaining).Error)
	require.Len(t, remaining, 1, "the foreign key cascades on user delete")
	require.Equal(t, b.user.ID, remaining[0].UserID)
}

func TestFalseValuesAreStoredOnCreate(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := api.create(a.token, `{"hour": 7, "minute": 0, "sound": "default", "snoozeEnabled": false, "isEnabled": false}`)
	require.False(t, created.SnoozeEnabled)
	require.False(t, created.IsEnabled)

	var stored alarm.Alarm
	require.NoError(t, api.db.First(&stored, created.ID).Error)
	require.False(t, stored.SnoozeEnabled, "false must not fall back to the column default")
	require.False(t, stored.IsEnabled, "false must not fall back to the column default")
}

func TestAlarmsAreEnabledUnlessTurnedOff(t *testing.T) {
	api, a, _ := newAlarmAPI(t)

	created := api.create(a.token, `{"hour": 7, "minute": 0, "sound": "default"}`)
	require.True(t, created.IsEnabled)

	response := api.do(http.MethodPut, path(created.ID), a.token, `{"hour": 7, "minute": 0, "sound": "default", "isEnabled": false}`)
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.False(t, decodeData[alarm.Alarm](t, response).IsEnabled)
}
