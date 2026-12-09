package alarm

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"loop.com/server/internal/httpx"
	"loop.com/server/internal/platform/auth"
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
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	alarms, err := h.service.ListAlarms(r.Context(), userID)
	if err != nil {
		writeAlarmError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, alarms)
}

func (h *Handler) GetAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_alarm_id", "Alarm ID must be a number")
		return
	}

	alarm, err := h.service.GetAlarm(r.Context(), userID, uint(alarmID))
	if err != nil {
		writeAlarmError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, alarm)
}

func (h *Handler) CreateAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var data AlarmRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		writeAlarmError(w, err)
		return
	}

	alarm, err := h.service.CreateAlarm(r.Context(), userID, data)
	if err != nil {
		writeAlarmError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, alarm)
}

func (h *Handler) UpdateAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_alarm_id", "Alarm ID must be a number")
		return
	}

	var data AlarmRequest
	if err := httpx.DecodeJSONBody(w, r, &data); err != nil {
		writeAlarmError(w, err)
		return
	}

	alarm, err := h.service.UpdateAlarm(r.Context(), userID, uint(alarmID), data)
	if err != nil {
		writeAlarmError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, alarm)
}

func (h *Handler) DeleteAlarm(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	alarmID, err := strconv.ParseUint(chi.URLParam(r, "alarmID"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_alarm_id", "Alarm ID must be a number")
		return
	}

	if err := h.service.DeleteAlarm(r.Context(), userID, uint(alarmID)); err != nil {
		writeAlarmError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeAlarmError(w http.ResponseWriter, err error) {
	var malformed *httpx.MalformedRequest

	switch {
	case errors.As(err, &malformed):
		httpx.Error(w, malformed.Status, "invalid_request_body", malformed.Message)
	case errors.Is(err, ErrAlarmNotFound):
		httpx.Error(w, http.StatusNotFound, "alarm_not_found", "Alarm not found")
	default:
		httpx.Error(w, http.StatusInternalServerError, "alarm_failed", "Could not process alarm")
	}
}
