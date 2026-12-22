package errors

type Kind string

func (k Kind) Error() string { return string(k) }

const (
	InternalServerError    Kind = "internal server error"
	RequestBodyFailed      Kind = "request body processing failed"
	AuthenticationRequired Kind = "authentication required"
	BearerTokenRequired    Kind = "bearer token required"
	InvalidToken           Kind = "invalid or expired token"
	InvalidUserID          Kind = "invalid user ID"
	AuthenticationRejected Kind = "authentication rejected"
	AuthenticationFailed   Kind = "authentication failed"
	UserNotFound           Kind = "user not found"
	UserUpdateFailed       Kind = "user update failed"
	UserDeleteFailed       Kind = "user delete failed"
	MorningWindowRequired  Kind = "morning window required"
	UserLookupFailed       Kind = "user lookup failed"
	OnboardingLookupFailed Kind = "onboarding lookup failed"
	OnboardingNotFound     Kind = "onboarding not found"
	OnboardingCompleted    Kind = "onboarding already completed"
	OnboardingSaveFailed   Kind = "onboarding save failed"
	InvalidAlarmID         Kind = "invalid alarm ID"
	AlarmNotFound          Kind = "alarm not found"
	AlarmFailed            Kind = "alarm failed"
	EmptyTaskPool          Kind = "task pool is empty"
	InvalidPoolTasks       Kind = "pool contains unknown tasks"
	PoolUserNotFound       Kind = "task pool user not found"
	TaskPoolFailed         Kind = "task pool failed"
	TasksLookupFailed      Kind = "task catalogue lookup failed"
	DatabaseUnavailable    Kind = "database unavailable"
)
