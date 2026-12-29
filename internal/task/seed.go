package task

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Seed(ctx context.Context, db *gorm.DB) error {
	// Asset keys are relative to the CDN origin path, not the S3 bucket root.
	tasks := []Task{
		{
			Slug:             "get-up",
			Name:             "Get Up",
			Summary:          "Walk 20 steps",
			Description:      "Walk 20 steps with your phone. Reach the step goal to unlock your apps.",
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
			Summary:          "300 steps",
			Description:      "Walk 300 steps with your phone. Reach the step goal to unlock your apps.",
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
			Summary:          "20 squats, phone in hand",
			Description:      "Hold your phone in your hand and complete 20 squats to unlock your apps.",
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
			Summary:          "5 puzzles",
			Description:      "Complete five in-app puzzles to wake up your mind and unlock your apps.",
			AssetKey:         "TaskMental.png",
			VerificationType: "puzzle_count",
			DefaultTarget:    5,
			TargetUnit:       "puzzles",
			IsActive:         true,
			SortOrder:        4,
		},
		{
			Slug:             "stretch",
			Name:             "Stretch",
			Summary:          "2 minutes",
			Description:      "Stretch for 2 minutes. Finish the timer to unlock your apps.",
			AssetKey:         "TaskWalk.png",
			VerificationType: "timer",
			DefaultTarget:    120,
			TargetUnit:       "seconds",
			IsActive:         true,
			SortOrder:        5,
		},
	}

	return db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name",
				"summary",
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
