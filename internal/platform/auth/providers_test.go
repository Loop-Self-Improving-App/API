package auth_test

import (
	"testing"

	"github.com/gorilla/sessions"
	"github.com/markbates/goth/gothic"
	"github.com/stretchr/testify/require"
	"loop.com/server/internal/config"
	"loop.com/server/internal/platform/auth"
)

func TestSignInCookieNeedsHTTPS(t *testing.T) {
	
	secure := func(environment string) bool {
		auth.NewAuth(config.Config{Environment: environment})
		return gothic.Store.(*sessions.CookieStore).Options.Secure
	}

	require.True(t, secure("production"))
	require.False(t, secure("development"), "localhost has no HTTPS")
}
