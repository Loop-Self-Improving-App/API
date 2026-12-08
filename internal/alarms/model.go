package alarm

import (
	"os/user"
	"time"

	"github.com/google/uuid"
)

type Alarm struct {
	ID     uint      `gorm:"primaryKey"`
	UserID uint      `gorm:"not null;uniqueIndex"` // one alarm per account for now
	User   user.User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// AlarmUUID is created once by the app and reused as the AlarmKit alarm ID on
	// every device, so a restored alarm is recognised instead of duplicated.
	AlarmUUID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex"`

	LocalWakeTime  string `gorm:"type:time;not null"`                  // wall-clock time, e.g. "07:30"
	RepeatWeekdays []int  `gorm:"serializer:json;type:jsonb;not null"` // ISO 8601: 1 = Monday … 7 = Sunday; empty = rings once
	IANATimeZone   string `gorm:"column:iana_time_zone;not null"`      // e.g. "Europe/Amsterdam"
	IsEnabled      bool   `gorm:"not null"`
	Label          string `gorm:"type:varchar(60);not null;default:''"`
	Sound          string `gorm:"type:varchar(30);not null;default:'default'"`
	SnoozeEnabled  bool   `gorm:"not null"`

	CreatedAt time.Time
	UpdatedAt time.Time
}

type AlarmRequest struct {
	AlarmID        string `json:"alarmId"`
	LocalWakeTime  string `json:"localWakeTime"`
	RepeatWeekdays []int  `json:"repeatWeekdays"`
	IANATimeZone   string `json:"ianaTimeZone"`
	IsEnabled      bool   `json:"isEnabled"`
	Label          string `json:"label"`
	Sound          string `json:"sound"`
	SnoozeEnabled  bool   `json:"snoozeEnabled"`
}

type AlarmResponse struct {
	ID             uint      `json:"id"`
	AlarmID        string    `json:"alarmId"`
	LocalWakeTime  string    `json:"localWakeTime"`
	RepeatWeekdays []int     `json:"repeatWeekdays"`
	IANATimeZone   string    `json:"ianaTimeZone"`
	IsEnabled      bool      `json:"isEnabled"`
	Label          string    `json:"label"`
	Sound          string    `json:"sound"`
	SnoozeEnabled  bool      `json:"snoozeEnabled"`
	UpdatedAt      time.Time `json:"updatedAt"`
}
