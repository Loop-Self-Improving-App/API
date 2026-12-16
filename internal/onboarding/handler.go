package onboarding

import (
	"encoding/json"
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

type OnboardingRequest struct {
	Answers     map[string]json.RawMessage `json:"answers"`
	CurrentStep int                        `json:"currentStep"`
}

func (h *Handler) UpdateOnboarding(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())

	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	var data OnboardingRequest

	err := httpx.DecodeJSONBody(w, r, &data)

	if err != nil {
		httpx.WriteError(w, err, platformerrors.RequestBodyFailed)
		return
	}

	if err := h.service.UpdateOnboarding(r.Context(), userID, data); err != nil {
		httpx.WriteError(w, err, platformerrors.OnboardingSaveFailed)
		return
	}

	w.WriteHeader(http.StatusNoContent)

}

func (h *Handler) CompleteOnboarding(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())

	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	var data OnboardingRequest

	err := httpx.DecodeJSONBody(w, r, &data)

	if err != nil {
		httpx.WriteError(w, err, platformerrors.RequestBodyFailed)
		return
	}

	if err := h.service.CompleteOnboarding(r.Context(), userID, data); err != nil {
		httpx.WriteError(w, err, platformerrors.OnboardingSaveFailed)
		return
	}

	w.WriteHeader(http.StatusNoContent)

}
