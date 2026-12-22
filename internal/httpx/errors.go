package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	platformerrors "loop.com/server/internal/platform/errors"
)

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorDefinition struct {
	status  int
	code    string
	message string
}

// errorCatalog is the single source of HTTP statuses, codes and public messages
// for application errors. Request validation supplies its own field details.
var errorCatalog = map[platformerrors.Kind]errorDefinition{
	platformerrors.InternalServerError:    {http.StatusInternalServerError, "internal_server_error", "An unexpected error occurred"},
	platformerrors.RequestBodyFailed:      {http.StatusInternalServerError, "internal_server_error", "Could not process request body"},
	platformerrors.AuthenticationRequired: {http.StatusUnauthorized, "unauthorized", "Authentication required"},
	platformerrors.BearerTokenRequired:    {http.StatusUnauthorized, "unauthorized", "Bearer token required"},
	platformerrors.InvalidToken:           {http.StatusUnauthorized, "unauthorized", "Invalid or expired token"},
	platformerrors.InvalidUserID:          {http.StatusUnauthorized, "unauthorized", "Invalid user ID"},
	platformerrors.AuthenticationRejected: {http.StatusUnauthorized, "authentication_failed", "Could not verify authentication"},
	platformerrors.AuthenticationFailed:   {http.StatusInternalServerError, "authentication_failed", "Could not authenticate user"},
	platformerrors.UserNotFound:           {http.StatusNotFound, "user_not_found", "User not found"},
	platformerrors.UserUpdateFailed:       {http.StatusInternalServerError, "user_update_failed", "Could not update user"},
	platformerrors.UserDeleteFailed:       {http.StatusInternalServerError, "user_delete_failed", "Could not delete user"},
	platformerrors.MorningWindowRequired:  {http.StatusUnprocessableEntity, "morning_window_required", "Choose a morning window of 30, 45, or 60 minutes before completing onboarding"},
	platformerrors.UserLookupFailed:       {http.StatusInternalServerError, "user_lookup_failed", "Could not load user"},
	platformerrors.OnboardingLookupFailed: {http.StatusInternalServerError, "onboarding_lookup_failed", "Could not load onboarding status"},
	platformerrors.OnboardingNotFound:     {http.StatusNotFound, "onboarding_not_found", "Onboarding not found"},
	platformerrors.OnboardingCompleted:    {http.StatusConflict, "onboarding_completed", "Completed onboarding cannot be updated"},
	platformerrors.OnboardingSaveFailed:   {http.StatusInternalServerError, "onboarding_save_failed", "Could not save onboarding"},
	platformerrors.InvalidAlarmID:         {http.StatusBadRequest, "invalid_alarm_id", "Alarm ID must be a number"},
	platformerrors.AlarmNotFound:          {http.StatusNotFound, "alarm_not_found", "Alarm not found"},
	platformerrors.AlarmFailed:            {http.StatusInternalServerError, "alarm_failed", "Could not process alarm"},
	platformerrors.EmptyTaskPool:          {http.StatusUnprocessableEntity, "empty_task_pool", "Task pool must contain at least one task"},
	platformerrors.InvalidPoolTasks:       {http.StatusUnprocessableEntity, "invalid_task_ids", "Every task ID must refer to a catalogue task"},
	platformerrors.PoolUserNotFound:       {http.StatusNotFound, "user_not_found", "User not found"},
	platformerrors.TaskPoolFailed:         {http.StatusInternalServerError, "task_pool_failed", "Could not process task pool"},
	platformerrors.TasksLookupFailed:      {http.StatusInternalServerError, "failed_to_get_tasks", "Could not load tasks"},
	platformerrors.DatabaseUnavailable:    {http.StatusServiceUnavailable, "database_unavailable", "database unavailable"},
}

// WriteError writes a known application error or a request validation error.
// Unknown errors use the optional fallback, otherwise InternalServerError.
// Raw error strings are never sent to the client.
func WriteError(w http.ResponseWriter, err error, fallback ...platformerrors.Kind) {
	definition := resolveError(err, fallback)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(definition.status)

	_ = json.NewEncoder(w).Encode(ErrorResponse{
		Error: ErrorBody{
			Code:    definition.code,
			Message: definition.message,
		},
	})
}

// WriteTextError uses the same catalogue for endpoints with a plain-text contract.
func WriteTextError(w http.ResponseWriter, err error, fallback ...platformerrors.Kind) {
	definition := resolveError(err, fallback)
	http.Error(w, definition.message, definition.status)
}

func resolveError(err error, fallback []platformerrors.Kind) errorDefinition {
	var malformed *MalformedRequest
	if errors.As(err, &malformed) && malformed != nil {
		return errorDefinition{malformed.Status, "invalid_request_body", malformed.Message}
	}

	var kind platformerrors.Kind
	if errors.As(err, &kind) {
		if definition, ok := errorCatalog[kind]; ok {
			return definition
		}
	}
	if len(fallback) > 0 {
		if definition, ok := errorCatalog[fallback[0]]; ok {
			return definition
		}
	}
	return errorCatalog[platformerrors.InternalServerError]
}
