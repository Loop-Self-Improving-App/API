package auth

import (
	"context"
	"net/http"
	"strings"

	"loop.com/server/internal/httpx"
	platformerrors "loop.com/server/internal/platform/errors"
)

type UserIDKey struct{}

func UserIDFromContext(ctx context.Context) (uint, bool) {
	userID, ok := ctx.Value(UserIDKey{}).(uint)
	return userID, ok
}

func (s *JWTService) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.Fields(r.Header.Get("Authorization"))

		if len(header) != 2 || !strings.EqualFold(header[0], "Bearer") {
			httpx.WriteError(w, platformerrors.BearerTokenRequired)
			return
		}

		token, err := s.ValidateToken(header[1])
		if err != nil {
			httpx.WriteError(w, platformerrors.InvalidToken)
			return
		}

		userID, err := s.ExtractUserID(token)
		if err != nil || userID == 0 {
			httpx.WriteError(w, platformerrors.InvalidUserID)
			return
		}

		ctx := context.WithValue(r.Context(), UserIDKey{}, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
