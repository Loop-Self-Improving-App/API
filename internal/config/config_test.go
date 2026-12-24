package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadRequiresSecretsOutsideDevelopment(t *testing.T) {
	tests := []struct {
		name, environment, jwtSecret, authKey string
		wantError                             bool
	}{
		{name: "development without secrets", environment: "development"},
		{name: "production without JWT secret", environment: "production", authKey: "key", wantError: true},
		{name: "production without auth key", environment: "production", jwtSecret: "secret", wantError: true},
		{name: "production with secrets", environment: "production", jwtSecret: "secret", authKey: "key"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://localhost/loop")
			t.Setenv("APP_ENV", tt.environment)
			t.Setenv("JWT_SECRET", tt.jwtSecret)
			t.Setenv("AUTH_KEY", tt.authKey)

			_, err := Load()
			if tt.wantError {
				require.ErrorContains(t, err, "JWT_SECRET and AUTH_KEY are required")
				return
			}
			require.NoError(t, err)
		})
	}
}
