package task

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Seed(ctx context.Context, db *gorm.DB) error {
	// Match WakeUpTask.all in the iOS app, including display order and asset casing.
	// Asset keys are relative to the CDN origin path, not the S3 bucket root.
	tasks := []Task{
		{
			Slug:             "get-up",
			Name:             "Get Up",
			Description:      "Walk 20 steps",
			AssetKey:         "TaskGetUp.png",
			VerificationType: "step_count",
			DefaultTarget:    20,
			TargetUnit:       "steps",
			IsActive:         true,
			SortOrder:        1,
		},
		{
			Slug:             "walk",
			Name:             "Walk",
			Description:      "300 steps",
			AssetKey:         "TaskWalk.png",
			VerificationType: "step_count",
			DefaultTarget:    300,
			TargetUnit:       "steps",
			IsActive:         true,
			SortOrder:        2,
		},
		{
			Slug:             "body",
			Name:             "Body Start",
			Description:      "20 squats, phone in hand",
			AssetKey:         "TaskBody.png",
			VerificationType: "squat_count",
			DefaultTarget:    20,
			TargetUnit:       "repetitions",
			IsActive:         true,
			SortOrder:        3,
		},
		{
			Slug:             "mental",
			Name:             "Mental Start",
			Description:      "5 puzzles",
			AssetKey:         "TaskMental.png",
			VerificationType: "puzzle_count",
			DefaultTarget:    5,
			TargetUnit:       "puzzles",
			IsActive:         true,
			SortOrder:        4,
		},
	}

	return db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name",
				"description",
				"asset_key",
				"verification_type",
				"default_target",
				"target_unit",
				"is_active",
				"sort_order",
			}),
		}).
		Create(&tasks).Error
}
