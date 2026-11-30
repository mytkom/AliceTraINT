package repository

import (
	"strings"

	"github.com/mytkom/AliceTraINT/internal/db/models"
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

// Match the result name supplied by the uploader, before storage adds a random suffix.
var plotCategories = []struct{ label, pattern string }{
	{"Precision-recall", "(^|_)precision[_-]recall($|_)"},
	{"Efficiency", "(^|_)efficiency($|_)"},
	{"Purity", "(^|_)purity($|_)"},
	{"F1 score", "(^|_)f1($|_)"},
	{"Loss", "(^|_)loss($|_)"},
	{"Training splits", "_split[.]train$"},
	{"Particle composition", "^particles$"},
	{"Correlations", "^all_particles$"},
	{"Detector availability", "^(anti){0,1}(pion|kaon|proton)$"},
	{"Missing detectors", "^missing_dets$"},
	{"Detector importance", "^(its|tpc|tof|trd)(_(its|tpc|tof|trd))*$"},
	{"Distributions", "(^|_)(hist|histogram|box|boxplot|density|2d)($|_)"},
}

func (r *trainingTaskResultRepository) Plots(taskID uint, search, category string, page int) (PlotPage, error) {
	var result PlotPage
	var classify strings.Builder
	classify.WriteString("COALESCE(NULLIF(trim(upload_category), ''), CASE ")
	var args []any
	for _, group := range plotCategories {
		classify.WriteString("WHEN stem ~ ? THEN ? ")
		args = append(args, group.pattern, group.label)
	}
	classify.WriteString("ELSE 'Other' END) AS category")
	names := r.db.Table("training_task_results AS results").
		Select(`results.id, results.created_at, results.name, results.category AS upload_category, files.path,
            regexp_replace(lower(results.name), '[.](png|jpg|jpeg|gif)$', '') AS stem`).
		Joins("JOIN files ON files.id = results.file_id AND files.deleted_at IS NULL").
		Where("results.training_task_id = ? AND results.type = ? AND results.deleted_at IS NULL", taskID, models.Image)
	classified := r.db.Table("(?) AS names", names).Select("names.*, "+classify.String(), args...)
	if err := r.db.Table("(?) AS groups", classified).Distinct("category").Order("category").Pluck("category", &result.Categories).Error; err != nil {
		return result, err
	}
	matches := r.db.Table("(?) AS plots", classified)
	if search != "" {
		matches = matches.Where("lower(name || ' ' || category) LIKE lower(?) ESCAPE '!'", taskListPattern(search))
	}
	if category != "" {
		matches = matches.Where("category = ?", category)
	}
	var count int64
	if err := matches.Count(&count).Error; err != nil {
		return result, err
	}
	result.Total = int(count)
	result.Page = max(1, min(page, (result.Total+PlotPageSize-1)/PlotPageSize))
	offset := (result.Page - 1) * PlotPageSize
	if result.Total > 0 {
		err := matches.Select("name, path, category").Order("created_at DESC, id ASC").Limit(PlotPageSize).Offset(offset).Scan(&result.Items).Error
		if err != nil {
			return result, err
		}
		result.First, result.Last = offset+1, offset+len(result.Items)
	}
	return result, nil
}
