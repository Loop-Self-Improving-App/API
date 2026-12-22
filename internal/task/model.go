package task

import (
	"time"

	"loop.com/server/internal/user"
)

type Task struct {
	ID               uint   `gorm:"primaryKey" json:"id"`
	Slug             string `gorm:"not null;uniqueIndex" json:"slug"`
	Name             string `gorm:"not null" json:"name"`
	Summary          string `gorm:"not null;default:''" json:"summary"`
	Description      string `gorm:"not null" json:"description"`
	AssetKey         string `gorm:"not null" json:"assetKey"`
	VerificationType string `gorm:"not null" json:"verificationType"`
	DefaultTarget    int    `gorm:"not null" json:"defaultTarget"`
	TargetUnit       string `gorm:"not null" json:"targetUnit"`
	IsActive         bool   `gorm:"not null" json:"isActive"`
	SortOrder        int    `gorm:"not null" json:"sortOrder"`

	CreatedAt time.Time `json:"createdAt"`
}

type UserTaskSelection struct {
	ID uint `gorm:"primaryKey"`

	UserID uint      `gorm:"not null;uniqueIndex:idx_user_task"`
	User   user.User `gorm:"constraint:OnDelete:CASCADE;"`

	TaskID uint `gorm:"not null;uniqueIndex:idx_user_task"`
	Task   Task `gorm:"constraint:OnDelete:RESTRICT;"`

	IsEnabled  bool `gorm:"not null"`
	SelectedAt time.Time
}

type UpdatePoolRequest struct {
	TaskIDs []uint `json:"taskIds"`
}
