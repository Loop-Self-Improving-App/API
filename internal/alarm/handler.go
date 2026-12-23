package alarm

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

func (h *Handler) ListAlarms(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	alarms, err := h.service.ListAlarms(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, alarms)
}

func (h *Handler) SyncAlarms(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	var data SyncRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	alarms, err := h.service.SyncAlarms(r.Context(), userID, data)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, alarms)
}
