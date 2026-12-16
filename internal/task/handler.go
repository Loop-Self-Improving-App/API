package task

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

func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	tasks, err := h.service.GetAll(r.Context())

	if err != nil {
		httpx.WriteError(w, err, platformerrors.TasksLookupFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, tasks)
}

type UpdatePoolRequest struct {
	TaskIDs []uint `json:"taskIds"`
}

func (h *Handler) GetPool(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())

	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	w.Header().Set("Cache-Control", "no-store")

	tasks, err := h.service.GetPool(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.TaskPoolFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, tasks)
}

func (h *Handler) UpdatePool(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	w.Header().Set("Cache-Control", "no-store")

	var data UpdatePoolRequest

	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		httpx.WriteError(w, err, platformerrors.TaskPoolFailed)
		return
	}

	tasks, err := h.service.UpdatePool(r.Context(), userID, data.TaskIDs)

	if err != nil {
		httpx.WriteError(w, err, platformerrors.TaskPoolFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, tasks)
}
