package alarm

import (
	"time"

	"loop.com/server/internal/user"
)

type Weekday string

const (
	Sunday    Weekday = "sunday"
	Monday    Weekday = "monday"
	Tuesday   Weekday = "tuesday"
	Wednesday Weekday = "wednesday"
	Thursday  Weekday = "thursday"
	Friday    Weekday = "friday"
	Saturday  Weekday = "saturday"
)

type Sound string

const (
	SoundDefault Sound = "default"
	SoundRadar   Sound = "radar"
	SoundBirds   Sound = "birds"
)

// The validate tags are checked by httpx.DecodeJSONBody.

// AlarmRequest is one alarm as the phone stores it. The phone creates the ID.
type AlarmRequest struct {
	ID            string    `json:"id"            validate:"uuid_rfc4122"`
	Hour          int       `json:"hour"          validate:"min=0,max=23"`
	Minute        int       `json:"minute"        validate:"min=0,max=59"`
	RepeatDays    []Weekday `json:"repeatDays"    validate:"required,unique,dive,oneof=sunday monday tuesday wednesday thursday friday saturday"`
	Label         string    `json:"label"         validate:"max=64"`
	Sound         Sound     `json:"sound"         validate:"oneof=default radar birds"`
	SnoozeEnabled bool      `json:"snoozeEnabled"`
	IsEnabled     bool      `json:"isEnabled"`
}

// SyncRequest is the body for PUT /alarms: every alarm the user has. An empty
// list clears the backup; a missing list is rejected.
type SyncRequest struct {
	Alarms []AlarmRequest `json:"alarms" validate:"required,max=50,unique=ID,dive"`
}

type Alarm struct {
	ID string `gorm:"type:uuid;primaryKey" json:"id"`

	UserID uint      `gorm:"not null;index" json:"-"`
	User   user.User `gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;" json:"-"`

	// Wall-clock time, not an instant: 07:30 stays 07:30 in any timezone.
	Hour   int `gorm:"not null" json:"hour"`
	Minute int `gorm:"not null" json:"minute"`

	IsRepeating   bool      `gorm:"not null;default:false" json:"isRepeating"`
	RepeatDays    []Weekday `gorm:"serializer:json;type:jsonb;not null" json:"repeatDays"`
	Label         string    `gorm:"size:64;not null;default:''" json:"label"`
	Sound         Sound     `gorm:"size:32;not null;default:'default'" json:"sound"`
	SnoozeEnabled bool      `gorm:"not null" json:"snoozeEnabled"`
	IsEnabled     bool      `gorm:"not null" json:"isEnabled"`

	IANATimeZone     *string `gorm:"column:iana_time_zone" json:"ianaTimeZone"`
	DeviceAlarmID    *string `json:"deviceAlarmId"`
	DeviceSyncStatus *string `json:"deviceSyncStatus"`
	IsPrimary        bool    `gorm:"not null;default:false" json:"isPrimary"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
