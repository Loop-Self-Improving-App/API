package alarm_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/httpx"
)

// Unit tests for the AlarmRequest validate tags, run through the same decoder
// the handlers use. No database or HTTP server is involved.

func decodeAlarmRequest(t *testing.T, body string) (alarm.AlarmRequest, error) {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/alarms", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	var data alarm.AlarmRequest
	err := httpx.DecodeJSONBody(httptest.NewRecorder(), request, &data)
	return data, err
}

func TestValidAlarmRequestDecodes(t *testing.T) {
	data, err := decodeAlarmRequest(t, `{
		"hour": 7,
		"minute": 30,
		"isRepeating": true,
		"repeatDays": ["monday", "wednesday", "friday"],
		"label": "Gym",
		"sound": "birds",
		"snoozeEnabled": true
	}`)

	require.NoError(t, err)
	require.Equal(t, alarm.AlarmRequest{
		Hour:          7,
		Minute:        30,
		IsRepeating:   true,
		RepeatDays:    []alarm.Weekday{alarm.Monday, alarm.Wednesday, alarm.Friday},
		Label:         "Gym",
		Sound:         alarm.SoundBirds,
		SnoozeEnabled: true,
	}, data)
}

func TestAlarmRequestBoundariesAreAccepted(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"midnight", `{"hour": 0, "minute": 0, "sound": "default"}`},
		{"last minute of the day", `{"hour": 23, "minute": 59, "sound": "default"}`},
		{"every weekday", `{"hour": 6, "minute": 0, "sound": "radar", "repeatDays": ["sunday","monday","tuesday","wednesday","thursday","friday","saturday"]}`},
		{"64-character label", `{"hour": 6, "minute": 0, "sound": "default", "label": "` + strings.Repeat("a", 64) + `"}`},
		// The limit counts characters, not bytes: 64 two-byte characters still fit.
		{"64 multi-byte characters", `{"hour": 6, "minute": 0, "sound": "default", "label": "` + strings.Repeat("é", 64) + `"}`},
		{"empty repeat days", `{"hour": 6, "minute": 0, "sound": "default", "repeatDays": []}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeAlarmRequest(t, tt.body)
			require.NoError(t, err)
		})
	}
}

func TestInvalidAlarmRequestsAreRejected(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		status  int
		message string
	}{
		{"hour above 23", `{"hour": 24, "minute": 0, "sound": "default"}`, http.StatusUnprocessableEntity, "hour failed on max=23"},
		{"negative hour", `{"hour": -1, "minute": 0, "sound": "default"}`, http.StatusUnprocessableEntity, "hour failed on min=0"},
		{"minute above 59", `{"hour": 7, "minute": 60, "sound": "default"}`, http.StatusUnprocessableEntity, "minute failed on max=59"},
		{"negative minute", `{"hour": 7, "minute": -5, "sound": "default"}`, http.StatusUnprocessableEntity, "minute failed on min=0"},
		{"unknown sound", `{"hour": 7, "minute": 0, "sound": "trumpet"}`, http.StatusUnprocessableEntity, "sound failed on oneof=default radar birds"},
		{"missing sound", `{"hour": 7, "minute": 0}`, http.StatusUnprocessableEntity, "sound failed on oneof=default radar birds"},
		{"unknown weekday", `{"hour": 7, "minute": 0, "sound": "default", "repeatDays": ["funday"]}`, http.StatusUnprocessableEntity, "repeatDays[0] failed on oneof=sunday monday tuesday wednesday thursday friday saturday"},
		{"duplicate weekday", `{"hour": 7, "minute": 0, "sound": "default", "repeatDays": ["monday", "monday"]}`, http.StatusUnprocessableEntity, "repeatDays failed on unique"},
		{"65-character label", `{"hour": 7, "minute": 0, "sound": "default", "label": "` + strings.Repeat("a", 65) + `"}`, http.StatusUnprocessableEntity, "label failed on max=64"},
		{"unknown field", `{"hour": 7, "minute": 0, "sound": "default", "userId": 2}`, http.StatusBadRequest, `Request body contains unknown field "userId"`},
		{"wrong type", `{"hour": "seven", "minute": 0, "sound": "default"}`, http.StatusBadRequest, ""},
		{"malformed JSON", `{"hour": 7,`, http.StatusBadRequest, ""},
		{"empty body", ``, http.StatusBadRequest, "Request body must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeAlarmRequest(t, tt.body)

			var malformed *httpx.MalformedRequest
			require.True(t, errors.As(err, &malformed), "expected a MalformedRequest, got %v", err)
			require.Equal(t, tt.status, malformed.Status)

			if tt.message != "" {
				require.Equal(t, tt.message, malformed.Message)
			}
		})
	}
}
