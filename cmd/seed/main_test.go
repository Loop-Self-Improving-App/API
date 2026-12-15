package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	require.EqualError(t, run(), "load configuration: DATABASE_URL is required")
}
