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

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	var data UpdateUserRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		httpx.WriteError(w, err, platformerrors.RequestBodyFailed)
		return
	}

	account, err := h.service.UpdateUser(r.Context(), userID, data)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.UserUpdateFailed)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, account)
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	if err := h.service.DeleteUser(r.Context(), userID); err != nil {
		httpx.WriteError(w, err, platformerrors.UserDeleteFailed)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
