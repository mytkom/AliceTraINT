package handler

import (
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestTaskLogRuns(t *testing.T) {
	start := time.Date(2026, 11, 27, 19, 0, 0, 0, time.UTC)
	status := func(s models.TrainingTaskStatus) *models.TrainingTaskStatus { return &s }
	var logs []models.TrainingTaskResult
	for i, upload := range []struct {
		name   string
		status *models.TrainingTaskStatus
	}{
		// An older first run without stored statuses failed during plotting.
		{"dataset_out.log", nil}, {"dataset_err.log", nil}, {"pdi_train_out.log", nil},
		{"pdi_train_err.log", nil}, {"pdi_plots_err.log", nil},
		// The restarted run completed.
		{"dataset_out.log", status(models.Training)}, {"dataset_err.log", status(models.Training)},
		{"pdi_train_out.log", status(models.Training)}, {"notes.log", status(models.Training)},
		{"pdi_plots_out.log", status(models.Benchmarking)}, {"pdi_plots_err.log", status(models.Benchmarking)},
		// A second restart that failed while preparing the dataset.
		{"dataset_err.log", status(models.Training)},
	} {
		logs = append(logs, models.TrainingTaskResult{
			Model: gorm.Model{ID: uint(i + 1), CreatedAt: start.Add(time.Duration(i) * time.Minute)},
			Name:  upload.name, Type: models.Log, TaskStatus: upload.status,
		})
	}
	// The repository returns the newest results first.
	for i, j := 0, len(logs)-1; i < j; i, j = i+1, j-1 {
		logs[i], logs[j] = logs[j], logs[i]
	}

	summary := func(run taskLogRun) (steps [][]string) {
		for _, step := range run.Steps {
			files := []string{step.Status.String()}
			for _, file := range step.Files {
				files = append(files, file.Name)
			}
			steps = append(steps, files)
		}
		return steps
	}
	runs := taskLogRuns(logs)
	assert.Len(t, runs, 3)
	assert.Equal(t, [][]string{{"Training", "dataset_err.log"}}, summary(runs[0]))
	assert.Equal(t, [][]string{
		{"Training", "dataset_out.log", "dataset_err.log", "pdi_train_out.log", "notes.log"},
		{"Benchmarking", "pdi_plots_out.log", "pdi_plots_err.log"},
	}, summary(runs[1]))
	assert.Equal(t, start.Add(5*time.Minute), runs[1].StartedAt)
	assert.Equal(t, start.Add(8*time.Minute), runs[1].Steps[0].UploadedAt)
	assert.Equal(t, [][]string{
		{"Training", "dataset_out.log", "dataset_err.log", "pdi_train_out.log", "pdi_train_err.log"},
		{"Benchmarking", "pdi_plots_err.log"},
	}, summary(runs[2]))
	assert.Empty(t, taskLogRuns(nil))
}
