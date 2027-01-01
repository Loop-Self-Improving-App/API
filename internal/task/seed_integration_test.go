package task_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func TestSeedCreatesIOSCatalogueAndPreservesSelectionsOnRerun(t *testing.T) {
	db := testutil.NewtDB(t)
	require.NoError(t, db.AutoMigrate(&user.User{}, &task.Task{}, &task.UserTaskSelection{}))

	ctx := context.Background()
	require.NoError(t, task.Seed(ctx, db))

	var tasks []task.Task
	require.NoError(t, db.Order("sort_order").Find(&tasks).Error)
	require.Len(t, tasks, 5)

	expected := []struct {
		slug, name, summary, description, asset, verification, unit string
		target                                                      int
	}{
		{"get-up", "Get Up", "Walk 20 steps", "Walk 20 steps with your phone. Reach the step goal to unlock your apps.", "TaskGetUp.png", "step_count", "steps", 20},
		{"walk", "Walk", "300 steps", "Walk 300 steps with your phone. Reach the step goal to unlock your apps.", "TaskWalk.png", "step_count", "steps", 300},
		{"body", "Body Start", "20 squats, phone in hand", "Hold your phone in your hand and complete 20 squats to unlock your apps.", "TaskBody.png", "squat_count", "repetitions", 20},
		{"mental", "Mental Start", "5 puzzles", "Complete five in-app puzzles to wake up your mind and unlock your apps.", "TaskMental.png", "puzzle_count", "puzzles", 5},
		{"stretch", "Stretch", "2 minutes", "Stretch for 2 minutes. Finish the timer to unlock your apps.", "TaskWalk.png", "timer", "seconds", 120},
	}
	for i, want := range expected {
		got := tasks[i]
		require.NotZero(t, got.ID)
		require.Equal(t, want.slug, got.Slug)
		require.Equal(t, want.name, got.Name)
		require.Equal(t, want.summary, got.Summary)
		require.Equal(t, want.description, got.Description)
		require.Equal(t, want.asset, got.AssetKey)
		require.Equal(t, want.verification, got.VerificationType)
		require.Equal(t, want.target, got.DefaultTarget)
		require.Equal(t, want.unit, got.TargetUnit)
		require.True(t, got.IsActive)
		require.Equal(t, i+1, got.SortOrder)
		require.False(t, got.CreatedAt.IsZero())
	}

	account := user.User{Email: "tasks@example.com", Name: "Task User"}
	require.NoError(t, db.Create(&account).Error)

	selections := []task.UserTaskSelection{
		{UserID: account.ID, TaskID: tasks[0].ID, IsEnabled: true, SelectedAt: time.Now().UTC()},
		{UserID: account.ID, TaskID: tasks[1].ID, IsEnabled: false, SelectedAt: time.Now().UTC()},
	}
	require.NoError(t, db.Create(&selections).Error)

	var originalSelections []task.UserTaskSelection
	require.NoError(t, db.Order("id").Find(&originalSelections).Error)

	// Upsert should restore catalogue metadata without replacing IDs or user choices.
	require.NoError(t, db.Model(&task.Task{}).
		Where("slug = ?", "get-up").
		Updates(map[string]any{
			"name":              "Old name",
			"summary":           "Old summary",
			"description":       "Old description",
			"asset_key":         "old.svg",
			"verification_type": "old_verification",
			"default_target":    999,
			"target_unit":       "old_unit",
			"is_active":         false,
			"sort_order":        99,
		}).Error)

	require.NoError(t, task.Seed(ctx, db))

	var reseeded []task.Task
	require.NoError(t, db.Order("sort_order").Find(&reseeded).Error)
	require.Equal(t, tasks, reseeded, "no duplicates, ID changes or creation timestamp changes")

	var savedSelections []task.UserTaskSelection
	require.NoError(t, db.Order("id").Find(&savedSelections).Error)
	require.Equal(t, originalSelections, savedSelections, "seeding never changes personal selections")
}

// AutoMigrate must also work against a populated catalogue from before summary existed.
func TestSeedMigratesExistingTaskCopyWithoutChangingSelections(t *testing.T) {
	db := testutil.NewtDB(t)
	require.NoError(t, db.AutoMigrate(&user.User{}, &task.Task{}, &task.UserTaskSelection{}))
	account := user.User{Email: "legacy-tasks@example.com", Name: "Legacy User"}
	require.NoError(t, db.Create(&account).Error)
	legacy := task.Task{Slug: "get-up", Name: "Get Up", Description: "Walk 20 steps", IsActive: true}
	require.NoError(t, db.Create(&legacy).Error)
	selection := task.UserTaskSelection{UserID: account.ID, TaskID: legacy.ID, IsEnabled: true, SelectedAt: time.Now().UTC()}
	require.NoError(t, db.Create(&selection).Error)
	// Simulate the old production schema, which has description but no summary.
	require.NoError(t, db.Exec("ALTER TABLE tasks DROP COLUMN summary").Error)
	require.NoError(t, db.AutoMigrate(&task.Task{}))
	require.NoError(t, task.Seed(context.Background(), db))
	var updated task.Task
	require.NoError(t, db.First(&updated, legacy.ID).Error)
	require.Equal(t, "Walk 20 steps", updated.Summary)
	require.Equal(t, "Walk 20 steps with your phone. Reach the step goal to unlock your apps.", updated.Description)
	var saved task.UserTaskSelection
	require.NoError(t, db.First(&saved, selection.ID).Error)
	require.Equal(t, legacy.ID, saved.TaskID)
	require.True(t, saved.IsEnabled)
}
