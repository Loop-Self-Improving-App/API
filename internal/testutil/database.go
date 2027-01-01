package testutil

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"gorm.io/gorm"
	"loop.com/server/internal/platform/database"
)

// startPostgres starts one Postgres container, the first time a test needs it.
// Later calls return the same connection string. Testcontainers removes the
// container shortly after the tests finish.
var startPostgres = sync.OnceValues(func() (string, error) {
	ctx := context.Background()

	container, err := tcpostgres.Run(
		ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("loop_test"),
		tcpostgres.WithUsername("test_user"),
		tcpostgres.WithPassword("test_password"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return "", err
	}

	return container.ConnectionString(ctx, "sslmode=disable")
})

var databaseCount atomic.Int64

// NewtDB returns a new, empty database, so tests never see each other's data.
func NewtDB(t *testing.T) *gorm.DB {
	t.Helper()

	if testing.Short() {
		t.Skip("needs Postgres")
	}

	dsn, err := startPostgres()
	require.NoError(t, err)

	name := fmt.Sprintf("test_%d", databaseCount.Add(1))
	require.NoError(t, connect(t, dsn).Exec("CREATE DATABASE "+name).Error)

	return connect(t, strings.Replace(dsn, "/loop_test?", "/"+name+"?", 1))
}

func connect(t *testing.T, dsn string) *gorm.DB {
	t.Helper()

	db, err := database.Connect(dsn)
	require.NoError(t, err)

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	return db
}
