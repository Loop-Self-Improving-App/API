package alarm

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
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

func (h *Handler) GetAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)

	if err != nil {
		httpx.WriteError(w, platformerrors.InvalidAlarmID)
		return
	}

	alarm, err := h.service.GetAlarm(r.Context(), userID, uint(alarmID))
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, alarm)
}

func (h *Handler) CreateAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	var data AlarmRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	alarm, err := h.service.CreateAlarm(r.Context(), userID, data)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	httpx.JSON(w, http.StatusCreated, alarm)
}

func (h *Handler) UpdateAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)
	if err != nil {
		httpx.WriteError(w, platformerrors.InvalidAlarmID)
		return
	}

	var data AlarmRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	alarm, err := h.service.UpdateAlarm(r.Context(), userID, uint(alarmID), data)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	httpx.JSON(w, http.StatusOK, alarm)
}

func (h *Handler) DeleteAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)
	if err != nil {
		httpx.WriteError(w, platformerrors.InvalidAlarmID)
		return
	}

	if err := h.service.DeleteAlarm(r.Context(), userID, uint(alarmID)); err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) DisableAllAlarms(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, platformerrors.AuthenticationRequired)
		return
	}

	if err := h.service.DisableAllAlarms(r.Context(), userID); err != nil {
		httpx.WriteError(w, err, platformerrors.AlarmFailed)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
