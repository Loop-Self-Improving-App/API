package task_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func newTaskAPI(t *testing.T) (*testutil.API, string) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&task.Task{}))

	account := user.User{Email: "catalogue@example.com", Name: "Catalogue User"}

	require.NoError(t, db.Create(&account).Error)

	token, err := jwt.GenerateToken(account.ID)
	require.NoError(t, err)

	router := chi.NewRouter()

	router.Route("/api/v1", func(r chi.Router) {
		task.RegisterRoutes(r, task.NewHandler(task.NewRepository(db, slog.Default())), jwt)
	})

	return testutil.NewAPI(t, db, router), token
}

func TestTasksRequireAuthentication(t *testing.T) {
	api, _ := newTaskAPI(t)

	tests := []struct {
		name, token string
	}{
		{"missing token", ""},
		{"invalid token", "invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := api.Do(http.MethodGet, "/tasks", tt.token, "")
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
		})
	}
}

func TestTasksReturnDatabaseFailure(t *testing.T) {
	api, token := newTaskAPI(t)

	// Make only this test's disposable database connection unavailable.
	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	response := api.Do(http.MethodGet, "/tasks", token, "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	failure := testutil.DecodeError(t, response)
	require.Equal(t, "failed_to_get_tasks", failure.Code)
	require.NotEmpty(t, failure.Message)
}

func TestTasksReturnEmptyCatalogue(t *testing.T) {
	api, token := newTaskAPI(t)

	response := api.Do(http.MethodGet, "/tasks", token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "text/plain; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `[]`, response.Body.String())
}

func TestTasksReturnCatalogueInDisplayOrder(t *testing.T) {
	api, token := newTaskAPI(t)

	require.NoError(t, task.Seed(context.Background(), api.DB))
	// The current repository includes inactive entries and sorts by SortOrder.
	require.NoError(t, api.DB.Model(&task.Task{}).Where("slug = ?", "get-up").
		Updates(map[string]any{"is_active": false, "sort_order": 5}).Error)

	for _, path := range []string{"/tasks", "/tasks/"} {
		t.Run(path, func(t *testing.T) {
			response := api.Do(http.MethodGet, path, token, "")
			require.Equal(t, http.StatusOK, response.Code)
			require.Equal(t, "text/plain; charset=utf-8", response.Header().Get("Content-Type"))

			var items []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &items))
			require.Len(t, items, 4)
			require.ElementsMatch(t, []string{
				"ID", "Slug", "Name", "Description", "AssetKey", "VerificationType",
				"DefaultTarget", "TargetUnit", "IsActive", "SortOrder", "CreatedAt",
			}, mapKeys(items[0]))

			for i, slug := range []string{"walk", "body", "mental", "get-up"} {
				require.JSONEq(t, `"`+slug+`"`, string(items[i]["Slug"]))
			}
			require.JSONEq(t, `false`, string(items[3]["IsActive"]))
			require.JSONEq(t, `"TaskWalk.svg"`, string(items[0]["AssetKey"]))
		})
	}
}

func mapKeys(values map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
