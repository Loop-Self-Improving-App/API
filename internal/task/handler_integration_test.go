package task_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func newTaskAPI(t *testing.T) (*testutil.API, string) {
	t.Helper()
	api, token, _ := newTaskAPIWithJWT(t)
	return api, token
}

func newTaskAPIWithJWT(t *testing.T) (*testutil.API, string, *platformAuth.JWTService) {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&task.Task{}, &task.UserTaskSelection{}))

	account := user.User{Email: "catalogue@example.com", Name: "Catalogue User"}

	require.NoError(t, db.Create(&account).Error)

	token, err := jwt.GenerateToken(account.ID)
	require.NoError(t, err)

	router := chi.NewRouter()

	router.Route("/api/v1", func(r chi.Router) {
		user.RegisterRoutes(r, user.NewHandler(nil), jwt)
		task.RegisterRoutes(r, task.NewHandler(task.NewService(task.NewRepository(db, slog.Default()))), jwt)
	})

	return testutil.NewAPI(t, db, router), token, jwt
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
	require.Equal(t, "Could not load tasks", failure.Message)
}

func TestTasksReturnEmptyCatalogue(t *testing.T) {
	api, token := newTaskAPI(t)

	response := api.Do(http.MethodGet, "/tasks", token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"data":[]}`, response.Body.String())
}

func TestTasksReturnCatalogueInDisplayOrder(t *testing.T) {
	api, token := newTaskAPI(t)

	require.NoError(t, task.Seed(context.Background(), api.DB))
	// The current repository includes inactive entries and sorts by SortOrder.
	require.NoError(t, api.DB.Model(&task.Task{}).Where("slug = ?", "get-up").
		Updates(map[string]any{"is_active": false, "sort_order": 6}).Error)

	for _, path := range []string{"/tasks", "/tasks/"} {
		t.Run(path, func(t *testing.T) {
			response := api.Do(http.MethodGet, path, token, "")
			require.Equal(t, http.StatusOK, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))

			items := testutil.DecodeData[[]map[string]json.RawMessage](t, response)
			require.Len(t, items, 5)
			require.ElementsMatch(t, []string{
				"id", "slug", "name", "summary", "description", "assetKey", "verificationType",
				"defaultTarget", "targetUnit", "isActive", "sortOrder", "createdAt",
			}, mapKeys(items[0]))

			for i, slug := range []string{"walk", "body", "mental", "stretch", "get-up"} {
				require.JSONEq(t, `"`+slug+`"`, string(items[i]["slug"]))
			}
			require.JSONEq(t, `false`, string(items[4]["isActive"]))
			require.JSONEq(t, `"TaskWalk.png"`, string(items[0]["assetKey"]))
			require.JSONEq(t, `"300 steps"`, string(items[0]["summary"]))
			require.JSONEq(t, `"Walk 300 steps with your phone. Reach the step goal to unlock your apps."`, string(items[0]["description"]))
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

const poolPath = "/users/me/task-pool"

func poolBody(ids ...uint) string {
	if ids == nil {
		ids = []uint{}
	}
	body, err := json.Marshal(task.UpdatePoolRequest{TaskIDs: ids})
	if err != nil {
		panic(err)
	}
	return string(body)
}

func seedPoolCatalogue(t *testing.T, api *testutil.API) []task.Task {
	t.Helper()
	require.NoError(t, task.Seed(context.Background(), api.DB))

	var tasks []task.Task
	require.NoError(t, api.DB.Order("sort_order").Find(&tasks).Error)

	return tasks
}

func TestTaskPoolLifecycle(t *testing.T) {
	api, token := newTaskAPI(t)
	tasks := seedPoolCatalogue(t, api)

	response := api.Do(http.MethodGet, poolPath, token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "no-store", response.Header().Get("Cache-Control"))
	require.JSONEq(t, `{"data":[]}`, response.Body.String())

	// Input order does not change catalogue display order.
	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[2].ID, tasks[0].ID))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, []task.Task{tasks[0], tasks[2]}, testutil.DecodeData[[]task.Task](t, response))

	var before []task.UserTaskSelection
	require.NoError(t, api.DB.Order("task_id").Find(&before).Error)
	require.Len(t, before, 2)
	require.True(t, before[0].IsEnabled)
	require.False(t, before[0].SelectedAt.IsZero())

	// Retrying (including duplicate IDs) keeps the same task membership.
	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[0].ID, tasks[2].ID, tasks[0].ID))
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, []task.Task{tasks[0], tasks[2]}, testutil.DecodeData[[]task.Task](t, response))
	require.Equal(t, int64(2), testutil.Count[task.UserTaskSelection](api))

	// Remove the first task and append another in one replacement.
	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[1].ID, tasks[2].ID))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, []task.Task{tasks[1], tasks[2]}, testutil.DecodeData[[]task.Task](t, response))

	response = api.Do(http.MethodGet, poolPath, token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, []task.Task{tasks[1], tasks[2]}, testutil.DecodeData[[]task.Task](t, response))

	// A previously removed task can be selected again.
	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[0].ID, tasks[1].ID, tasks[2].ID))
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, tasks[:3], testutil.DecodeData[[]task.Task](t, response))
	require.Equal(t, int64(3), testutil.Count[task.UserTaskSelection](api))

	response = api.Do(http.MethodPut, poolPath, token, poolBody())
	require.Equal(t, http.StatusUnprocessableEntity, response.Code)
	require.Equal(t, "empty_task_pool", testutil.DecodeError(t, response).Code)

	response = api.Do(http.MethodGet, poolPath, token, "")
	require.Equal(t, tasks[:3], testutil.DecodeData[[]task.Task](t, response))
	// Personal changes leave the shared catalogue intact.
	require.Equal(t, int64(5), testutil.Count[task.Task](api))
}

func TestTaskPoolIsScopedToAuthenticatedUser(t *testing.T) {
	api, token, jwt := newTaskAPIWithJWT(t)
	tasks := seedPoolCatalogue(t, api)
	other := user.User{Email: "other@example.com", Name: "Other User"}
	require.NoError(t, api.DB.Create(&other).Error)

	otherToken, err := jwt.GenerateToken(other.ID)
	require.NoError(t, err)

	response := api.Do(http.MethodPut, poolPath, token, poolBody(tasks[0].ID))
	require.Equal(t, http.StatusOK, response.Code)

	response = api.Do(http.MethodGet, poolPath, otherToken, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"data":[]}`, response.Body.String())

	response = api.Do(http.MethodPut, poolPath, otherToken, poolBody(tasks[1].ID))
	require.Equal(t, http.StatusOK, response.Code)

	response = api.Do(http.MethodPut, poolPath, otherToken, poolBody())
	require.Equal(t, http.StatusUnprocessableEntity, response.Code)

	response = api.Do(http.MethodGet, poolPath, token, "")
	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, tasks[:1], testutil.DecodeData[[]task.Task](t, response))
}

func TestTaskPoolRoutesRequireAuthentication(t *testing.T) {
	api, _, jwt := newTaskAPIWithJWT(t)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		for _, token := range []string{"", "invalid"} {
			response := api.Do(method, poolPath, token, poolBody(1))
			require.Equal(t, http.StatusUnauthorized, response.Code)
			require.Equal(t, "unauthorized", testutil.DecodeError(t, response).Code)
		}
	}

	deletedUserToken, err := jwt.GenerateToken(999999)
	require.NoError(t, err)

	response := api.Do(http.MethodPut, poolPath, deletedUserToken, poolBody(1))
	require.Equal(t, http.StatusNotFound, response.Code)
	require.Equal(t, "user_not_found", testutil.DecodeError(t, response).Code)
}

func TestTaskPoolRequiresAtLeastOneTask(t *testing.T) {
	api, token := newTaskAPI(t)
	tasks := seedPoolCatalogue(t, api)

	response := api.Do(http.MethodPut, poolPath, token, poolBody(tasks[0].ID))
	require.Equal(t, http.StatusOK, response.Code)

	var before []task.UserTaskSelection
	require.NoError(t, api.DB.Find(&before).Error)

	for _, body := range []string{`{"taskIds":[]}`, `{}`, `null`, `{"taskIds":null}`} {
		response = api.Do(http.MethodPut, poolPath, token, body)
		require.Equal(t, http.StatusUnprocessableEntity, response.Code, response.Body.String())
		require.Equal(t, "empty_task_pool", testutil.DecodeError(t, response).Code)
		require.Equal(t, "Task pool must contain at least one task", testutil.DecodeError(t, response).Message)

		var after []task.UserTaskSelection
		require.NoError(t, api.DB.Find(&after).Error)
		require.Equal(t, before, after)
	}
}

func TestTaskPoolUsesDatabaseTaskReferences(t *testing.T) {
	api, token := newTaskAPI(t)
	tasks := seedPoolCatalogue(t, api)
	require.NoError(t, api.DB.Model(&task.Task{}).Where("id = ?", tasks[1].ID).Update("is_active", false).Error)

	tasks[1].IsActive = false

	// Availability is catalogue metadata, not an extra pool validation rule.
	response := api.Do(http.MethodPut, poolPath, token, poolBody(tasks[1].ID))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, tasks[1:2], testutil.DecodeData[[]task.Task](t, response))

	response = api.Do(http.MethodGet, poolPath, token, "")
	require.Equal(t, tasks[1:2], testutil.DecodeData[[]task.Task](t, response))

	var before []task.UserTaskSelection
	require.NoError(t, api.DB.Find(&before).Error)

	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[2].ID, 999999))
	require.Equal(t, http.StatusUnprocessableEntity, response.Code, response.Body.String())
	require.Equal(t, "invalid_task_ids", testutil.DecodeError(t, response).Code)

	var after []task.UserTaskSelection
	require.NoError(t, api.DB.Find(&after).Error)
	require.Equal(t, before, after)
}

func TestTaskPoolReturnsDatabaseFailure(t *testing.T) {
	api, token := newTaskAPI(t)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		response := api.Do(method, poolPath, token, poolBody(1))
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.Equal(t, "task_pool_failed", testutil.DecodeError(t, response).Code)
		require.Equal(t, "Could not process task pool", testutil.DecodeError(t, response).Message)
	}
}

func TestTaskPoolRollsBackWhenAddingFails(t *testing.T) {
	api, token := newTaskAPI(t)
	tasks := seedPoolCatalogue(t, api)

	response := api.Do(http.MethodPut, poolPath, token, poolBody(tasks[0].ID))
	require.Equal(t, http.StatusOK, response.Code)

	var before []task.UserTaskSelection
	require.NoError(t, api.DB.Find(&before).Error)
	// This disposable database fails an insert after the old selection was deleted.
	require.NoError(t, api.DB.Exec(`CREATE FUNCTION reject_selection() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'test insert failure'; END;
		$$ LANGUAGE plpgsql`).Error)
	require.NoError(t, api.DB.Exec(`CREATE TRIGGER reject_selection
		BEFORE INSERT ON user_task_selections FOR EACH ROW EXECUTE FUNCTION reject_selection()`).Error)

	response = api.Do(http.MethodPut, poolPath, token, poolBody(tasks[1].ID))
	require.Equal(t, http.StatusInternalServerError, response.Code)

	var after []task.UserTaskSelection
	require.NoError(t, api.DB.Find(&after).Error)
	require.Equal(t, before, after)
}
