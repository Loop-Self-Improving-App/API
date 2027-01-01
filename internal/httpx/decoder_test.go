package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/httpx"
)

type person struct {
	Name string `json:"name" validate:"required"`
}

func decode(body, contentType string) (person, error) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)

	var result person
	err := httpx.DecodeJSONBody(httptest.NewRecorder(), request, &result)
	return result, err
}

func TestDecodeReadsJSON(t *testing.T) {
	result, err := decode(`{"name":"Sam"}`, "application/json; charset=utf-8")

	require.NoError(t, err)
	require.Equal(t, "Sam", result.Name)
}

// Every feature reads its requests with this decoder, so these cases are
// tested once here instead of in each feature.
func TestDecodeRejectsBadJSON(t *testing.T) {
	const jsonType = "application/json"

	tests := []struct {
		name, body, contentType string
		status                  int
	}{
		{"empty body", ``, jsonType, http.StatusBadRequest},
		{"cut off", `{"name":`, jsonType, http.StatusBadRequest},
		{"bad syntax", `{name}`, jsonType, http.StatusBadRequest},
		{"wrong type", `{"name":1}`, jsonType, http.StatusBadRequest},
		{"unknown field", `{"name":"Sam","age":30}`, jsonType, http.StatusBadRequest},
		{"two objects", `{"name":"Sam"} {}`, jsonType, http.StatusBadRequest},
		{"not JSON type", `{"name":"Sam"}`, "text/plain", http.StatusUnsupportedMediaType},
		{"over 1 MB", `{"name":"` + strings.Repeat("x", 1<<20) + `"}`, jsonType, http.StatusRequestEntityTooLarge},
		{"fails validation", `{}`, jsonType, http.StatusUnprocessableEntity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.body, tt.contentType)

			var bad *httpx.MalformedRequest
			require.ErrorAs(t, err, &bad)
			require.Equal(t, tt.status, bad.Status)
		})
	}
}
