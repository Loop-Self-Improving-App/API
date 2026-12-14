package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMainStartupFailures(t *testing.T) {
	// Execute the real entry point in a child process because it calls os.Exit.
	if os.Getenv("LOOP_TEST_API_MAIN") == "1" {
		main()
		return
	}

	executable, err := os.Executable()
	require.NoError(t, err)

	tests := []struct {
		name        string
		databaseURL string
		wantLog     string
		wantError   string
	}{
		{
			name:        "missing database URL",
			databaseURL: "",
			wantLog:     "Configuration failed",
			wantError:   "DATABASE_URL is required",
		},
		{
			name:        "invalid database URL",
			databaseURL: "postgres://%",
			wantLog:     "Database connection failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			command := exec.CommandContext(ctx, executable, "-test.run=^TestMainStartupFailures$")
			// Remove inherited values so these tests cannot use a real database.
			for _, entry := range os.Environ() {
				if strings.HasPrefix(entry, "DATABASE_URL=") ||
					strings.HasPrefix(entry, "LOOP_TEST_API_MAIN=") {
					continue
				}
				command.Env = append(command.Env, entry)
			}
			command.Env = append(command.Env,
				"LOOP_TEST_API_MAIN=1",
				"DATABASE_URL="+tt.databaseURL,
			)

			output, err := command.CombinedOutput()
			require.NoError(t, ctx.Err(), "API process timed out: %s", output)

			var exitError *exec.ExitError
			
			require.ErrorAs(t, err, &exitError, "output: %s", output)
			require.Equal(t, 1, exitError.ExitCode(), "output: %s", output)
			require.Contains(t, string(output), tt.wantLog)

			if tt.wantError != "" {
				require.Contains(t, string(output), tt.wantError)
			}
		})
	}
}
