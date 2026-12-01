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

// taskLogRun holds the logs of one run of a task. A restarted task keeps the
// logs of its earlier runs.
type taskLogRun struct {
	Steps     []taskLogStep
	StartedAt time.Time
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

// taskLogRuns groups logs by run and by the task status at upload, newest run
// first. A new run starts when the status goes back, as after a restart, or
// when a log name the current run already holds is uploaded again.
func taskLogRuns(logs []models.TrainingTaskResult) []taskLogRun {
	sorted := slices.Clone(logs)
	slices.SortStableFunc(sorted, func(a, b models.TrainingTaskResult) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return int(a.ID) - int(b.ID)
	})

	var runs []taskLogRun
	var names map[string]bool
	for _, log := range sorted {
		status := taskLogStatus(log)
		run := len(runs) - 1
		if run < 0 || names[log.Name] || status < runs[run].Steps[len(runs[run].Steps)-1].Status {
			runs = append(runs, taskLogRun{StartedAt: log.CreatedAt})
			names = map[string]bool{}
			run++
		}
		names[log.Name] = true
		steps := &runs[run].Steps
		if len(*steps) == 0 || (*steps)[len(*steps)-1].Status != status {
			*steps = append(*steps, taskLogStep{Status: status})
		}
		step := &(*steps)[len(*steps)-1]
		step.Files = append(step.Files, log)
		step.UploadedAt = log.CreatedAt
	}
	slices.Reverse(runs)
	return runs
}
