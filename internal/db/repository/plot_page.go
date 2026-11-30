package repository

import (
	"strings"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"gorm.io/gorm"
)

const PlotPageSize = 6

type Plot struct {
	Name, Path, Category string
}

func (p Plot) Thumbnail() string {
	return "/plot-thumbnails/" + strings.TrimPrefix(p.Path, "/data/")
}

type PlotPage struct {
	Items                    []Plot
	Categories               []string
	Page, First, Last, Total int
}

func (r *trainingTaskResultRepository) Plots(taskID uint, search, category string, page int) (PlotPage, error) {
	var result PlotPage
	matches := r.db.Table("training_task_results AS results").
		Joins("JOIN files ON files.id = results.file_id AND files.deleted_at IS NULL").
		Where("results.training_task_id = ? AND results.type = ? AND results.deleted_at IS NULL", taskID, models.Image).
		Session(&gorm.Session{})
	if err := matches.Where("results.category <> ''").Distinct("results.category").Order("results.category").Pluck("results.category", &result.Categories).Error; err != nil {
		return result, err
	}
	if search != "" {
		matches = matches.Where("lower(concat_ws(' ', results.name, results.category)) LIKE lower(?) ESCAPE '!'", taskListPattern(search))
	}
	if category != "" {
		matches = matches.Where("results.category = ?", category)
	}
	var count int64
	if err := matches.Count(&count).Error; err != nil {
		return result, err
	}
	result.Total = int(count)
	result.Page = max(1, min(page, (result.Total+PlotPageSize-1)/PlotPageSize))
	offset := (result.Page - 1) * PlotPageSize
	if result.Total > 0 {
		err := matches.Select("results.name, files.path, results.category").Order("results.created_at DESC, results.id ASC").Limit(PlotPageSize).Offset(offset).Scan(&result.Items).Error
		if err != nil {
			return result, err
		}
		result.First, result.Last = offset+1, offset+len(result.Items)
	}
	return result, nil
}
