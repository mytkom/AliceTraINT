package models

import (
	"time"

	"github.com/mytkom/AliceTraINT/internal/jalien"
	"gorm.io/gorm"
)

type TrainingDataset struct {
	gorm.Model
	// Only active datasets reserve their name, so a removed dataset's name can be reused.
	Name                    string           `gorm:"type:varchar(255);not null;uniqueIndex:idx_training_datasets_active_name,where:deleted_at IS NULL"`
	AODFiles                []jalien.AODFile `gorm:"serializer:json"`
	IsONe                   bool
	AnchorProdTimestampFrom time.Time
	AnchorProdTimestampTo   time.Time
	UserId                  uint
	User                    User
}
