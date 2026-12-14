package testutil

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"loop.com/server/internal/httpx"
)

type API struct {
	T      *testing.T
	DB     *gorm.DB
	Router http.Handler
}

func NewAPI(t *testing.T, db *gorm.DB, router http.Handler) *API {
	t.Helper()

	return &API{T: t, DB: db, Router: router}
}

func (api *API) Do(method, path, token, body string) *httptest.ResponseRecorder {
	api.T.Helper()

	request := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response := httptest.NewRecorder()
	api.Router.ServeHTTP(response, request)
	return response
}

func DecodeData[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()

	var envelope struct {
		Data T `json:"data"`
	}

	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope), response.Body.String())
	return envelope.Data
}

func DecodeError(t *testing.T, response *httptest.ResponseRecorder) httpx.ErrorBody {
	t.Helper()

	var envelope httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope), response.Body.String())
	return envelope.Error
}

func Create[T any](api *API, path, token, body string) T {
	api.T.Helper()

	response := api.Do(http.MethodPost, path, token, body)
	require.Equal(api.T, http.StatusCreated, response.Code, response.Body.String())
	return DecodeData[T](api.T, response)
}

func Count[T any](api *API) int64 {
	api.T.Helper()

	var n int64
	require.NoError(api.T, api.DB.Model(new(T)).Count(&n).Error)
	return n
}
