package task_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/task"
	"loop.com/server/internal/testutil"
	"loop.com/server/internal/user"
)

func newTaskService(t *testing.T) (*gorm.DB, *task.Service, []user.User, []task.Task) {
	t.Helper()
	db, _, _ := testutil.AuthFixture(t)
	require.NoError(t, db.AutoMigrate(&task.Task{}, &task.UserTaskSelection{}))
	require.NoError(t, task.Seed(context.Background(), db))

	accounts := []user.User{{Email: "task-a@example.com"}, {Email: "task-b@example.com"}}
	require.NoError(t, db.Create(&accounts).Error)

	service := task.NewService(task.NewRepository(db, slog.Default()))

	catalogue, err := service.GetAll(context.Background())
	require.NoError(t, err)

	return db, service, accounts, catalogue
}

func TestTaskServiceSavesPoolAndPreservesOwnership(t *testing.T) {
	db, service, accounts, catalogue := newTaskService(t)
	ctx := context.Background()
	require.Len(t, catalogue, 4)

	pool, err := service.GetPool(ctx, accounts[0].ID)
	require.NoError(t, err)
	require.NotNil(t, pool)
	require.Empty(t, pool)

	pool, err = service.UpdatePool(ctx, accounts[0].ID, []uint{catalogue[2].ID, catalogue[0].ID, catalogue[2].ID})
	require.NoError(t, err)
	require.Equal(t, []task.Task{catalogue[0], catalogue[2]}, pool)

	var selections []task.UserTaskSelection
	require.NoError(t, db.Where("user_id = ?", accounts[0].ID).Find(&selections).Error)
	require.Len(t, selections, 2, "duplicate IDs produce one selection")

	for _, selection := range selections {
		require.True(t, selection.IsEnabled)
		require.False(t, selection.SelectedAt.IsZero())
	}

	_, err = service.UpdatePool(ctx, accounts[1].ID, []uint{catalogue[1].ID})
	require.NoError(t, err)

	pool, err = service.UpdatePool(ctx, accounts[0].ID, []uint{catalogue[3].ID})
	require.NoError(t, err)
	require.Equal(t, catalogue[3:4], pool)

	otherPool, err := service.GetPool(ctx, accounts[1].ID)
	require.NoError(t, err)
	require.Equal(t, catalogue[1:2], otherPool)

	for _, ids := range [][]uint{nil, {}} {
		_, err = service.UpdatePool(ctx, accounts[0].ID, ids)
		require.ErrorIs(t, err, platformerrors.EmptyTaskPool)
	}

	_, err = service.UpdatePool(ctx, accounts[0].ID, []uint{catalogue[0].ID, 999999})
	require.ErrorIs(t, err, platformerrors.InvalidPoolTasks)

	pool, err = service.GetPool(ctx, accounts[0].ID)
	require.NoError(t, err)
	require.Equal(t, catalogue[3:4], pool, "rejected updates preserve the previous pool")

	_, err = service.UpdatePool(ctx, 999999, []uint{catalogue[0].ID})
	require.ErrorIs(t, err, platformerrors.PoolUserNotFound)

	unchangedCatalogue, err := service.GetAll(ctx)
	require.NoError(t, err)
	require.Equal(t, catalogue, unchangedCatalogue)
}

func TestTaskServicePropagatesCanceledRequestsAndDatabaseFailures(t *testing.T) {
	db, service, accounts, catalogue := newTaskService(t)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := service.GetAll(canceled)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.GetPool(canceled, accounts[0].ID)
	require.ErrorIs(t, err, context.Canceled)

	_, err = service.UpdatePool(canceled, accounts[0].ID, []uint{catalogue[0].ID})
	require.ErrorIs(t, err, context.Canceled)

	var count int64
	require.NoError(t, db.Model(&task.UserTaskSelection{}).Count(&count).Error)
	require.Zero(t, count)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())

	_, err = service.GetAll(context.Background())
	require.Error(t, err)

	_, err = service.GetPool(context.Background(), accounts[0].ID)
	require.Error(t, err)

	_, err = service.UpdatePool(context.Background(), accounts[0].ID, []uint{catalogue[0].ID})
	require.Error(t, err)
}

func TestTaskServiceConcurrentSavesDoNotMerge(t *testing.T) {
	_, service, accounts, catalogue := newTaskService(t)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var group sync.WaitGroup
	for _, ids := range [][]uint{{catalogue[1].ID}, {catalogue[2].ID, catalogue[3].ID}} {
		group.Add(1)
		go func(ids []uint) {
			defer group.Done()
			<-start

			_, err := service.UpdatePool(context.Background(), accounts[0].ID, ids)
			errs <- err
		}(ids)
	}
	close(start)
	group.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	pool, err := service.GetPool(context.Background(), accounts[0].ID)
	require.NoError(t, err)

	if len(pool) == 1 {
		require.Equal(t, catalogue[1:2], pool)
	} else {
		require.Equal(t, catalogue[2:4], pool)
	}
}
