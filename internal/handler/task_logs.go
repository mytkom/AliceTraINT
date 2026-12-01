package handler

import (
	"slices"
	"strings"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
)

// taskLogStep holds the logs uploaded while the task had one status.
type taskLogStep struct {
	Status     models.TrainingTaskStatus
	Files      []models.TrainingTaskResult
	UploadedAt time.Time
}

// taskLogStatus is the task status a log was uploaded in. Logs uploaded before
// the status was stored fall back to the training module's file names.
func taskLogStatus(log models.TrainingTaskResult) models.TrainingTaskStatus {
	if log.TaskStatus != nil {
		return *log.TaskStatus
	}
	if strings.HasPrefix(log.Name, "pdi_plots_") {
		return models.Benchmarking
	}
	return models.Training
}

// taskLogSteps groups logs by the task status at upload, in status order, with
// each group's logs in upload order.
func taskLogSteps(logs []models.TrainingTaskResult) []taskLogStep {
	sorted := slices.Clone(logs)
	slices.SortStableFunc(sorted, func(a, b models.TrainingTaskResult) int {
		return a.CreatedAt.Compare(b.CreatedAt)
	})
	var steps []taskLogStep
	for _, log := range sorted {
		status := taskLogStatus(log)
		i := slices.IndexFunc(steps, func(step taskLogStep) bool { return step.Status == status })
		if i < 0 {
			steps = append(steps, taskLogStep{Status: status})
			i = len(steps) - 1
		}
		steps[i].Files = append(steps[i].Files, log)
		steps[i].UploadedAt = log.CreatedAt
	}
	slices.SortStableFunc(steps, func(a, b taskLogStep) int { return int(a.Status) - int(b.Status) })
	return steps
}
