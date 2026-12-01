package handler

import (
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestTaskLogSteps(t *testing.T) {
	start := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	benchmarking := models.Benchmarking
	var logs []models.TrainingTaskResult
	for i, upload := range []struct {
		name   string
		status *models.TrainingTaskStatus
	}{
		// Logs uploaded before the status was stored.
		{"dataset_out.log", nil}, {"pdi_train_err.log", nil}, {"pdi_plots_out.log", nil},
		{"notes.log", &benchmarking},
	} {
		logs = append(logs, models.TrainingTaskResult{
			Model: gorm.Model{CreatedAt: start.Add(time.Duration(i) * time.Minute)},
			Name:  upload.name, TaskStatus: upload.status,
		})
	}
	// The repository returns the newest results first.
	newestFirst := []models.TrainingTaskResult{logs[3], logs[2], logs[1], logs[0]}

	steps := taskLogSteps(newestFirst)
	assert.Len(t, steps, 2)
	assert.Equal(t, models.Training, steps[0].Status)
	assert.Equal(t, "dataset_out.log", steps[0].Files[0].Name)
	assert.Equal(t, "pdi_train_err.log", steps[0].Files[1].Name)
	assert.Equal(t, start.Add(time.Minute), steps[0].UploadedAt)
	assert.Equal(t, models.Benchmarking, steps[1].Status)
	assert.Equal(t, []string{"pdi_plots_out.log", "notes.log"}, []string{steps[1].Files[0].Name, steps[1].Files[1].Name})
	assert.Empty(t, taskLogSteps(nil))
}
