package task

import (
	"time"

	"loop.com/server/internal/user"
)

type Task struct {
	ID               uint   `gorm:"primaryKey"`
	Slug             string `gorm:"not null;uniqueIndex"`
	Name             string `gorm:"not null"`
	Description      string `gorm:"not null"`
	AssetKey         string `gorm:"not null"`
	VerificationType string `gorm:"not null"`
	DefaultTarget    int    `gorm:"not null"`
	TargetUnit       string `gorm:"not null"`
	IsActive         bool   `gorm:"not null"`
	SortOrder        int    `gorm:"not null"`

	CreatedAt time.Time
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
