package user

import "time"

// The account inside the application
type User struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatarUrl"`

	// Nil means the user has not selected a duration during onboarding yet.
	MorningWindowMin *int `gorm:"check:chk_users_morning_window_min,morning_window_min IN (30, 45, 60)" json:"morningWindowMin"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// The Provider identity associated with the user, Google, Apple, etc.
type AuthIdentity struct {
	ID uint `gorm:"primaryKey"`

	UserID uint `gorm:"not null;index"`
	User   User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	Provider       string `gorm:"not null;uniqueIndex:idx_auth_provider_user"`
	ProviderUserID string `gorm:"not null;uniqueIndex:idx_auth_provider_user"`

	CreatedAt time.Time
	UpdatedAt time.Time
}

type UpdateUserRequest struct {
	MorningWindowMin int `json:"morningWindowMin" validate:"oneof=30 45 60"`
}

type FindUserResponse struct {
	User               *User `json:"user"`
	RequiredOnboarding bool  `json:"requiresOnboarding"`
}
