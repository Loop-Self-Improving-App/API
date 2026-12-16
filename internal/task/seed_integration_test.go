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
	require.Len(t, tasks, 4)

	expected := []struct {
		slug, name, description, asset, verification, unit string
		target                                             int
	}{
		{"get-up", "Get Up", "Walk 20 steps", "TaskGetUp.png", "step_count", "steps", 20},
		{"walk", "Walk", "300 steps", "TaskWalk.png", "step_count", "steps", 300},
		{"body", "Body Start", "20 squats, phone in hand", "TaskBody.png", "squat_count", "repetitions", 20},
		{"mental", "Mental Start", "5 puzzles", "TaskMental.png", "puzzle_count", "puzzles", 5},
	}
	for i, want := range expected {
		got := tasks[i]
		require.NotZero(t, got.ID)
		require.Equal(t, want.slug, got.Slug)
		require.Equal(t, want.name, got.Name)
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
