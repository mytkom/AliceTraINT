package models

import (
	"database/sql/driver"
	"fmt"

	"gorm.io/gorm"
)

type TrainingTaskResultType uint

const (
	Log TrainingTaskResultType = iota
	Image
	Onnx
)

func (s *TrainingTaskResultType) Scan(value interface{}) error {
	val, ok := value.(int64)
	if !ok {
		return fmt.Errorf("failed to scan TrainingTaskStatus")
	}
	*s = TrainingTaskResultType(val)
	return nil
}

func (s TrainingTaskResultType) Value() (driver.Value, error) {
	return int64(s), nil
}

type TrainingTaskResult struct {
	gorm.Model
	Name        string
	Type        TrainingTaskResultType
	Description string
	Category    *string `gorm:"type:text" json:",omitempty"`
	// TaskStatus is the task's status when the result was uploaded. It is
	// empty for results uploaded before the column existed.
	TaskStatus     *TrainingTaskStatus `gorm:"type:smallint" json:",omitempty"`
	FileId         uint
	File           File
	TrainingTaskId uint
	TrainingTask   TrainingTask
}
