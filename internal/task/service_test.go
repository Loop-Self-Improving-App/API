package task_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/task"
)

type taskRepositoryStub struct {
	getAll     func(context.Context) ([]task.Task, error)
	getPool    func(context.Context, uint) ([]task.Task, error)
	updatePool func(context.Context, uint, []task.UserTaskSelection) ([]task.Task, error)
}

func (r taskRepositoryStub) GetAll(ctx context.Context) ([]task.Task, error) {
	return r.getAll(ctx)
}

func (r taskRepositoryStub) GetPool(ctx context.Context, userID uint) ([]task.Task, error) {
	return r.getPool(ctx, userID)
}

func (r taskRepositoryStub) UpdatePool(ctx context.Context, userID uint, selections []task.UserTaskSelection) ([]task.Task, error) {
	return r.updatePool(ctx, userID, selections)
}

func TestUpdatePoolRejectsEmptySelectionsBeforeUsingRepository(t *testing.T) {
	// A nil repository makes the test fail if validation ever reaches persistence.
	service := task.NewService(nil)
	for _, ids := range [][]uint{nil, {}} {
		tasks, err := service.UpdatePool(context.Background(), 1, ids)
		require.ErrorIs(t, err, platformerrors.EmptyTaskPool)
		require.Nil(t, tasks)
	}
}

func TestTaskServicePreparesOneEnabledSelectionPerTask(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	before := time.Now().UTC()
	want := []task.Task{{ID: 2}, {ID: 4}}
	calls := 0
	service := task.NewService(taskRepositoryStub{updatePool: func(received context.Context, userID uint, selections []task.UserTaskSelection) ([]task.Task, error) {
		calls++
		require.Same(t, ctx, received)
		require.Equal(t, uint(42), userID)
		require.Len(t, selections, 2)

		for i, id := range []uint{2, 4} {
			require.Equal(t, uint(42), selections[i].UserID)
			require.Equal(t, id, selections[i].TaskID)
			require.True(t, selections[i].IsEnabled)
			require.False(t, selections[i].SelectedAt.Before(before))
			require.False(t, selections[i].SelectedAt.After(time.Now().UTC()))
		}
		require.Equal(t, selections[0].SelectedAt, selections[1].SelectedAt)

		return want, nil
	}})
	input := []uint{2, 4, 2}

	got, err := service.UpdatePool(ctx, 42, input)
	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Equal(t, 1, calls)
	require.Equal(t, []uint{2, 4, 2}, input, "normalizing the pool must not mutate the caller's IDs")
}

func TestTaskServicePropagatesRepositoryFailures(t *testing.T) {
	failure := errors.New("repository unavailable")
	service := task.NewService(taskRepositoryStub{
		getAll:  func(context.Context) ([]task.Task, error) { return nil, failure },
		getPool: func(context.Context, uint) ([]task.Task, error) { return nil, failure },
		updatePool: func(context.Context, uint, []task.UserTaskSelection) ([]task.Task, error) {
			return nil, failure
		},
	})

	_, err := service.GetAll(context.Background())
	require.ErrorIs(t, err, failure)

	_, err = service.GetPool(context.Background(), 42)
	require.ErrorIs(t, err, failure)

	_, err = service.UpdatePool(context.Background(), 42, []uint{1})
	require.ErrorIs(t, err, failure)
}
