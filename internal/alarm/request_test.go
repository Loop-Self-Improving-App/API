package alarm_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/alarm"
	"loop.com/server/internal/httpx"
)

// Unit tests for the validate tags, run through the same decoder the handlers
// use. No database or HTTP server is involved.

func decodeSyncRequest(body string) (alarm.SyncRequest, error) {
	request := httptest.NewRequest(http.MethodPut, "/alarms", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")

	var data alarm.SyncRequest
	err := httpx.DecodeJSONBody(httptest.NewRecorder(), request, &data)
	return data, err
}

// withFields is a valid alarm with some fields replaced; JSON keeps the last value of a key.
func withFields(fields string) string {
	return syncBody(strings.TrimSuffix(alarmBody(idA, 7, 0), "}") + "," + fields + "}")
}

func TestSyncRequestBoundariesAreAccepted(t *testing.T) {
	many := make([]string, 50)
	for i := range many {
		many[i] = alarmBody(fmt.Sprintf("00000000-0000-4000-8000-%012d", i), 7, 0)
	}

	tests := []struct{ name, body string }{
		{"no alarms", syncBody()},
		{"fifty alarms", syncBody(many...)},
		{"uppercase ID", withFields(`"id": "C70ED2EB-5B03-4C4A-9A7F-ADCB5B90E425"`)},
		{"midnight", withFields(`"hour": 0, "minute": 0`)},
		{"last minute of the day", withFields(`"hour": 23, "minute": 59`)},
		{"every weekday", withFields(`"repeatDays": ["sunday","monday","tuesday","wednesday","thursday","friday","saturday"]`)},
		// The limit counts characters, not bytes: 64 two-byte characters still fit.
		{"64 multi-byte characters", withFields(`"label": "` + strings.Repeat("é", 64) + `"`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeSyncRequest(tt.body)
			require.NoError(t, err)
		})
	}

	_, err := decodeSyncRequest(syncBody(append(many, alarmBody(idA, 7, 0))...))
	require.ErrorContains(t, err, "alarms failed on max=50")
}

func TestInvalidSyncRequestsAreRejected(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
		message    string
	}{
		{"missing list", `{}`, http.StatusUnprocessableEntity, "alarms failed on required"},
		{"null list", `{"alarms": null}`, http.StatusUnprocessableEntity, "alarms failed on required"},
		{"duplicate IDs", syncBody(alarmBody(idA, 7, 0), alarmBody(idA, 8, 0)), http.StatusUnprocessableEntity, "alarms failed on unique=ID"},
		{"invalid ID", withFields(`"id": "1"`), http.StatusUnprocessableEntity, "id failed on uuid_rfc4122"},
		{"hour above 23", withFields(`"hour": 24`), http.StatusUnprocessableEntity, "hour failed on max=23"},
		{"negative minute", withFields(`"minute": -1`), http.StatusUnprocessableEntity, "minute failed on min=0"},
		{"unknown sound", withFields(`"sound": "trumpet"`), http.StatusUnprocessableEntity, "sound failed on oneof=default radar birds"},
		{"missing repeat days", withFields(`"repeatDays": null`), http.StatusUnprocessableEntity, "repeatDays failed on required"},
		{"unknown weekday", withFields(`"repeatDays": ["funday"]`), http.StatusUnprocessableEntity, "repeatDays[0] failed on oneof=sunday monday tuesday wednesday thursday friday saturday"},
		{"duplicate weekday", withFields(`"repeatDays": ["monday", "monday"]`), http.StatusUnprocessableEntity, "repeatDays failed on unique"},
		{"65-character label", withFields(`"label": "` + strings.Repeat("a", 65) + `"`), http.StatusUnprocessableEntity, "label failed on max=64"},
		{"unknown field", withFields(`"userId": 2`), http.StatusBadRequest, `Request body contains unknown field "userId"`},
		{"wrong type", withFields(`"hour": "seven"`), http.StatusBadRequest, ""},
		{"malformed JSON", `{"alarms": [`, http.StatusBadRequest, ""},
		{"empty body", ``, http.StatusBadRequest, "Request body must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decodeSyncRequest(tt.body)

			var malformed *httpx.MalformedRequest
			require.True(t, errors.As(err, &malformed), "expected a MalformedRequest, got %v", err)
			require.Equal(t, tt.status, malformed.Status)

			if tt.message != "" {
				require.Equal(t, tt.message, malformed.Message)
			}
		})
	}
}
