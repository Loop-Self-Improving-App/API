package task_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	platformAuth "loop.com/server/internal/platform/auth"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

const poolPath = "/users/me/task-pool"

// taskAPI is the task API on a real database, with all tasks seeded and two users.
type taskAPI struct {
	*testutil.API
	tokenA, tokenB string
	ids            map[string]uint // Task IDs by slug, such as "walk".
}

func newTaskAPI(t *testing.T) taskAPI {
	t.Helper()

	db, _, jwt := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&task.Task{}, &task.UserTaskSelection{}))
	require.NoError(t, task.Seed(context.Background(), db))

	users := []user.User{{Email: "a@example.com"}, {Email: "b@example.com"}}
	require.NoError(t, db.Create(&users).Error)

	tokenA, err := jwt.GenerateToken(users[0].ID)
	require.NoError(t, err)
	tokenB, err := jwt.GenerateToken(users[1].ID)
	require.NoError(t, err)

	var tasks []task.Task
	require.NoError(t, db.Find(&tasks).Error)
	ids := make(map[string]uint)
	for _, item := range tasks {
		ids[item.Slug] = item.ID
	}

	handler := task.NewHandler(task.NewService(task.NewRepository(db, slog.Default())))
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		task.RegisterRoutes(r, handler, jwt)
	})

	return taskAPI{testutil.NewAPI(t, db, router), tokenA, tokenB, ids}
}

// poolBody builds the request that picks these tasks.
func (api taskAPI) poolBody(slugs ...string) string {
	api.T.Helper()

	var request task.UpdatePoolRequest
	for _, slug := range slugs {
		request.TaskIDs = append(request.TaskIDs, api.ids[slug])
	}

	body, err := json.Marshal(request)
	require.NoError(api.T, err)
	return string(body)
}

func (api taskAPI) savePool(token string, slugs ...string) {
	api.T.Helper()

	response := api.Do(http.MethodPut, poolPath, token, api.poolBody(slugs...))
	require.Equal(api.T, http.StatusOK, response.Code, response.Body.String())
}

// list returns the slugs of the tasks that a GET request returns.
func (api taskAPI) list(path, token string) []string {
	api.T.Helper()

	response := api.Do(http.MethodGet, path, token, "")
	require.Equal(api.T, http.StatusOK, response.Code, response.Body.String())

	slugs := []string{}
	for _, item := range testutil.DecodeData[[]task.Task](api.T, response) {
		slugs = append(slugs, item.Slug)
	}
	return slugs
}

func TestListTasksInOrder(t *testing.T) {
	api := newTaskAPI(t)

	// Inactive tasks are listed too. The phone decides what to show.
	require.NoError(t, api.DB.Model(&task.Task{}).Where("slug = ?", "get-up").
		Updates(map[string]any{"sort_order": 6, "is_active": false}).Error)

	require.Equal(t, []string{"walk", "body", "mental", "stretch", "get-up"}, api.list("/tasks", api.tokenA))
}

func TestPoolStartsEmpty(t *testing.T) {
	api := newTaskAPI(t)

	// The app expects [], never null.
	response := api.Do(http.MethodGet, poolPath, api.tokenA, "")
	require.JSONEq(t, `{"data":[]}`, response.Body.String())
}

func TestPoolSavesTasks(t *testing.T) {
	api := newTaskAPI(t)

	// Duplicates are ignored, and the list comes back in display order.
	api.savePool(api.tokenA, "body", "get-up", "body")

	require.Equal(t, []string{"get-up", "body"}, api.list(poolPath, api.tokenA))
}

func TestPoolReplacesTasks(t *testing.T) {
	api := newTaskAPI(t)
	api.savePool(api.tokenA, "get-up", "body")

	api.savePool(api.tokenA, "walk", "body")

	require.Equal(t, []string{"walk", "body"}, api.list(poolPath, api.tokenA))
}

func TestPoolKeepsUsersSeparate(t *testing.T) {
	api := newTaskAPI(t)

	api.savePool(api.tokenA, "walk")
	api.savePool(api.tokenB, "mental")

	require.Equal(t, []string{"walk"}, api.list(poolPath, api.tokenA))
	require.Equal(t, []string{"mental"}, api.list(poolPath, api.tokenB))
}

func TestFailedPoolKeepsTasks(t *testing.T) {
	api := newTaskAPI(t)
	api.savePool(api.tokenA, "walk")

	// The old tasks are deleted before the unknown one is refused, so this
	// only passes if the delete is undone.
	response := api.Do(http.MethodPut, poolPath, api.tokenA, `{"taskIds":[999999]}`)
	require.Equal(t, http.StatusUnprocessableEntity, response.Code)
	require.Equal(t, "invalid_task_ids", testutil.DecodeError(t, response).Code)

	require.Equal(t, []string{"walk"}, api.list(poolPath, api.tokenA))
}

// Two saves at the same moment must not mix. One of them wins completely.
func TestPoolSavesDoNotMix(t *testing.T) {
	api := newTaskAPI(t)
	bodies := []string{api.poolBody("walk"), api.poolBody("body", "mental")}

	// One round could pass by luck.
	for range 10 {
		codes := make([]int, len(bodies))
		var group sync.WaitGroup
		for i, body := range bodies {
			group.Go(func() {
				codes[i] = api.Do(http.MethodPut, poolPath, api.tokenA, body).Code
			})
		}
		group.Wait()

		require.Equal(t, []int{http.StatusOK, http.StatusOK}, codes)
		require.Contains(t, [][]string{{"walk"}, {"body", "mental"}}, api.list(poolPath, api.tokenA))
	}
}

func TestPoolDeletedUser(t *testing.T) {
	api := newTaskAPI(t)
	require.NoError(t, api.DB.Delete(&user.User{}, "email = ?", "a@example.com").Error)

	response := api.Do(http.MethodPut, poolPath, api.tokenA, api.poolBody("walk"))

	require.Equal(t, http.StatusNotFound, response.Code)
	require.Equal(t, "user_not_found", testutil.DecodeError(t, response).Code)
}

func TestTasksRequireLogin(t *testing.T) {
	api := newTaskAPI(t)

	require.Equal(t, http.StatusUnauthorized, api.Do(http.MethodGet, "/tasks", "", "").Code)
	require.Equal(t, http.StatusUnauthorized, api.Do(http.MethodGet, poolPath, "", "").Code)
	require.Equal(t, http.StatusUnauthorized, api.Do(http.MethodPut, poolPath, "", api.poolBody("walk")).Code)
}

func TestTasksDatabaseDown(t *testing.T) {
	api := newTaskAPI(t)

	sqlDB, err := api.DB.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	require.Equal(t, http.StatusInternalServerError, api.Do(http.MethodGet, "/tasks", api.tokenA, "").Code)
	require.Equal(t, http.StatusInternalServerError, api.Do(http.MethodGet, poolPath, api.tokenA, "").Code)
	require.Equal(t, http.StatusInternalServerError, api.Do(http.MethodPut, poolPath, api.tokenA, api.poolBody("walk")).Code)
}

// The seed runs again whenever the tasks change, so it must update them in
// place and never lose what users picked.
func TestSeedAgainKeepsPools(t *testing.T) {
	api := newTaskAPI(t)
	api.savePool(api.tokenA, "walk")

	var before []task.Task
	require.NoError(t, api.DB.Order("id").Find(&before).Error)
	require.NoError(t, api.DB.Model(&task.Task{}).Where("slug = ?", "walk").Update("name", "Old name").Error)

	require.NoError(t, task.Seed(context.Background(), api.DB))

	var after []task.Task
	require.NoError(t, api.DB.Order("id").Find(&after).Error)
	require.Equal(t, before, after)
	require.Equal(t, []string{"walk"}, api.list(poolPath, api.tokenA))
}

func TestSeedUpgradesOldTasks(t *testing.T) {
	api := newTaskAPI(t)
	require.NoError(t, api.DB.Exec("ALTER TABLE tasks DROP COLUMN summary").Error)

	require.NoError(t, api.DB.AutoMigrate(&task.Task{}))
	require.NoError(t, task.Seed(context.Background(), api.DB))

	var walk task.Task
	require.NoError(t, api.DB.First(&walk, "slug = ?", "walk").Error)
	require.NotEmpty(t, walk.Summary)
}

func TestPoolRejectsBadInput(t *testing.T) {
	// No repository: bad input must be rejected before anything is saved.
	handler := task.NewHandler(task.NewService(nil))

	tests := []struct {
		name, body string
		status     int
		code       string
	}{
		{"no tasks", `{"taskIds":[]}`, http.StatusUnprocessableEntity, "empty_task_pool"},
		{"missing list", `{}`, http.StatusUnprocessableEntity, "empty_task_pool"},
		{"ID is text", `{"taskIds":["one"]}`, http.StatusBadRequest, "invalid_request_body"},
		{"unknown field", `{"taskIds":[1],"userId":2}`, http.StatusBadRequest, "invalid_request_body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, poolPath, strings.NewReader(tt.body))
			request = request.WithContext(context.WithValue(request.Context(), platformAuth.UserIDKey{}, uint(1)))
			response := httptest.NewRecorder()

			handler.UpdatePool(response, request)

			require.Equal(t, tt.status, response.Code)
			require.Equal(t, tt.code, testutil.DecodeError(t, response).Code)
		})
	}
}

// The phone reads these exact field names, so renaming one breaks the app.
func TestTaskJSON(t *testing.T) {
	body, err := json.Marshal(task.Task{
		ID: 1, Slug: "walk", Name: "Walk", Summary: "300 steps", Description: "Walk 300 steps.",
		AssetKey: "TaskWalk.png", VerificationType: "step_count", DefaultTarget: 300, TargetUnit: "steps",
		IsActive: true, SortOrder: 2, CreatedAt: time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)

	require.JSONEq(t, `{
		"id": 1, "slug": "walk", "name": "Walk", "summary": "300 steps", "description": "Walk 300 steps.",
		"assetKey": "TaskWalk.png", "verificationType": "step_count", "defaultTarget": 300, "targetUnit": "steps",
		"isActive": true, "sortOrder": 2, "createdAt": "2027-01-01T08:00:00Z"
	}`, string(body))
}
