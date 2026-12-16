package user

import (
	"net/http"

	"loop.com/server/internal/httpx"
	"loop.com/server/internal/platform/auth"
	platformerrors "loop.com/server/internal/platform/errors"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

type FindUserResponse struct {
	User               *User `json:"user"`
	RequiredOnboarding bool  `json:"requiresOnboarding"`
}

func (h *Handler) FindUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())

	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	user, err := h.service.FindByID(r.Context(), userID)

	if err != nil {
		httpx.WriteError(w, err, platformerrors.UserLookupFailed)
		return
	}

	completed, err := h.service.HasCompletedOnboarding(r.Context(), userID)

	if err != nil {
		httpx.WriteError(w, err, platformerrors.OnboardingLookupFailed)
		return
	}

	w.Header().Set("Cache-Control", "no-store")

	httpx.JSON(w, http.StatusOK, FindUserResponse{
		User:               user,
		RequiredOnboarding: !completed,
	})
}
