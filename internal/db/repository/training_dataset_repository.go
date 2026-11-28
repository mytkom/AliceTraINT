package repository

import (
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/jalien"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const TrainingDatasetPageSize = 25
const TrainingDatasetRunPageSize = 50
const trainingDatasetPeriodPreviewSize = 3

type TrainingDatasetListQuery struct {
	Name, Period, Run, Sort    string
	CreatedFrom, CreatedBefore time.Time
	OwnerID                    uint
	Page                       int
}

type TrainingDatasetListItem struct {
	models.TrainingDataset
	Periods      []jalien.AODPeriodSummary
	ExtraPeriods int
	FileCount    int
	TotalSize    uint64
}

type TrainingDatasetPage struct {
	Datasets []TrainingDatasetListItem
	HasNext  bool
}

type TrainingDatasetDetails struct {
	Dataset models.TrainingDataset
	Periods []jalien.AODPeriodSummary
	HasNext bool
}

type TrainingDatasetRepository interface {
	Create(trainingDataset *models.TrainingDataset) error
	GetByID(id uint) (*models.TrainingDataset, error)
	GetAll() ([]models.TrainingDataset, error)
	GetAllUser(userId uint) ([]models.TrainingDataset, error)
	List(query TrainingDatasetListQuery) (TrainingDatasetPage, error)
	OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error)
	Details(id uint, page int) (TrainingDatasetDetails, error)
	Delete(userId uint, id uint) error
}

type trainingDatasetRepository struct {
	db *gorm.DB
}

func NewTrainingDatasetRepository(db *gorm.DB) TrainingDatasetRepository {
	return &trainingDatasetRepository{db: db}
}

func (r *trainingDatasetRepository) Create(trainingDataset *models.TrainingDataset) error {
	return r.db.Create(trainingDataset).Error
}

func (r *trainingDatasetRepository) allWithDependencies() *gorm.DB {
	return r.db.Joins("User").Order("\"training_datasets\".\"created_at\" desc")
}

func (r *trainingDatasetRepository) GetByID(id uint) (*models.TrainingDataset, error) {
	var trainingDataset models.TrainingDataset
	if err := r.allWithDependencies().First(&trainingDataset, id).Error; err != nil {
		return nil, err
	}
	return &trainingDataset, nil
}

func (r *trainingDatasetRepository) GetAll() ([]models.TrainingDataset, error) {
	var trainingDatasets []models.TrainingDataset
	if err := r.allWithDependencies().Find(&trainingDatasets).Error; err != nil {
		return nil, err
	}
	return trainingDatasets, nil
}

func (r *trainingDatasetRepository) GetAllUser(userId uint) ([]models.TrainingDataset, error) {
	var trainingDatasets []models.TrainingDataset
	if err := r.allWithDependencies().Find(&trainingDatasets, r.db.Where("\"user_id\" = ?", userId)).Error; err != nil {
		return nil, err
	}
	return trainingDatasets, nil
}

func (r *trainingDatasetRepository) List(query TrainingDatasetListQuery) (TrainingDatasetPage, error) {
	db := r.db.Model(&models.TrainingDataset{}).
		Select("training_datasets.id, training_datasets.name, training_datasets.user_id, training_datasets.created_at, training_datasets.updated_at").
		Joins("User")
	if query.Name != "" {
		db = db.Where("LOWER(training_datasets.name) LIKE LOWER(?) ESCAPE '!'", taskListPattern(query.Name))
	}
	if query.OwnerID != 0 {
		db = db.Where("training_datasets.user_id = ?", query.OwnerID)
	}
	if !query.CreatedFrom.IsZero() {
		db = db.Where("training_datasets.created_at >= ?", query.CreatedFrom)
	}
	if !query.CreatedBefore.IsZero() {
		db = db.Where("training_datasets.created_at < ?", query.CreatedBefore)
	}

	if query.Period != "" || query.Run != "" {
		// Apply both predicates to the same file so a run in a different
		// period cannot satisfy the combined filter.
		files := r.db.Table(r.aodFileRows() + " AS file").Select("1")
		if query.Period != "" {
			files = files.Where("LOWER(file.value ->> 'LHCPeriod') = LOWER(?)", query.Period)
		}
		if query.Run != "" {
			files = files.Where("CAST(COALESCE(file.value ->> 'RunNumber', '0') AS NUMERIC) = CAST(? AS NUMERIC)", query.Run)
		}
		db = db.Where("EXISTS (?)", files)
	}

	column, desc := "created_at", true
	switch query.Sort {
	case "oldest":
		desc = false
	case "updated":
		column = "updated_at"
	case "name-asc", "name-desc":
		column, desc = "name", query.Sort == "name-desc"
	}
	var datasets []models.TrainingDataset
	err := db.Order(clause.OrderByColumn{Column: clause.Column{Table: "training_datasets", Name: column}, Desc: desc}).
		Order(clause.OrderByColumn{Column: clause.Column{Table: "training_datasets", Name: "id"}, Desc: desc}).
		Offset((max(query.Page, 1) - 1) * TrainingDatasetPageSize).Limit(TrainingDatasetPageSize + 1).
		Find(&datasets).Error
	if err != nil || len(datasets) == 0 {
		return TrainingDatasetPage{}, err
	}

	page := TrainingDatasetPage{HasNext: len(datasets) > TrainingDatasetPageSize}
	datasets = datasets[:min(len(datasets), TrainingDatasetPageSize)]
	ids := make([]uint, 0, len(datasets))
	for _, dataset := range datasets {
		ids = append(ids, dataset.ID)
		page.Datasets = append(page.Datasets, TrainingDatasetListItem{TrainingDataset: dataset})
	}

	// Aggregate only the displayed datasets. Keep whole-dataset totals while
	// limiting the period preview returned for each dataset.
	var periods []struct {
		DatasetID    uint
		LHCPeriod    string
		FileCount    int
		TotalSize    uint64
		DatasetFiles int
		DatasetSize  uint64
		PeriodCount  int
	}
	err = r.db.Raw(`
		WITH periods AS (
			SELECT training_datasets.id AS dataset_id, COALESCE(file.value ->> 'LHCPeriod', '') AS lhc_period,
				COUNT(*) AS file_count, SUM(COALESCE(CAST(file.value ->> 'Size' AS NUMERIC), 0)) AS total_size
			FROM training_datasets CROSS JOIN `+r.aodFileRows()+` AS file
			WHERE training_datasets.id IN ?
			GROUP BY training_datasets.id, lhc_period
		), previews AS (
			SELECT periods.*,
				SUM(file_count) OVER (PARTITION BY dataset_id) AS dataset_files,
				SUM(total_size) OVER (PARTITION BY dataset_id) AS dataset_size,
				COUNT(*) OVER (PARTITION BY dataset_id) AS period_count,
				ROW_NUMBER() OVER (
					PARTITION BY dataset_id ORDER BY CASE WHEN LOWER(lhc_period) = LOWER(?) THEN 0 ELSE 1 END, lhc_period
				) AS period_number
			FROM periods
		)
		SELECT dataset_id, lhc_period, file_count, total_size, dataset_files, dataset_size, period_count
		FROM previews WHERE period_number <= ? ORDER BY dataset_id, period_number`, ids, query.Period, trainingDatasetPeriodPreviewSize).
		Scan(&periods).Error
	if err != nil {
		return TrainingDatasetPage{}, err
	}
	items := make(map[uint]*TrainingDatasetListItem, len(page.Datasets))
	for i := range page.Datasets {
		item := &page.Datasets[i]
		items[item.ID] = item
	}
	for _, period := range periods {
		item := items[period.DatasetID]
		item.Periods = append(item.Periods, jalien.AODPeriodSummary{
			LHCPeriod: period.LHCPeriod, FileCount: period.FileCount, TotalSize: period.TotalSize,
		})
		item.FileCount = period.DatasetFiles
		item.TotalSize = period.DatasetSize
		item.ExtraPeriods = max(0, period.PeriodCount-trainingDatasetPeriodPreviewSize)
	}
	return page, nil
}

func (r *trainingDatasetRepository) OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error) {
	db := r.db.Table("users").Select("id, " + ownerFilterLabel + " AS name").
		Where("users.deleted_at IS NULL").
		Where("EXISTS (SELECT 1 FROM training_datasets WHERE training_datasets.user_id = users.id AND training_datasets.deleted_at IS NULL)")
	return listFilterChoices(db, ownerFilterLabel, search, selected)
}

func (r *trainingDatasetRepository) Details(id uint, page int) (TrainingDatasetDetails, error) {
	var details TrainingDatasetDetails
	err := r.db.Model(&models.TrainingDataset{}).
		Select("training_datasets.id, training_datasets.name, training_datasets.user_id, training_datasets.created_at, training_datasets.updated_at").
		Joins("User").First(&details.Dataset, id).Error
	if err != nil {
		return details, err
	}

	// Paging runs keeps each run intact. Period totals include every run,
	// including those on another page.
	var runs []struct {
		jalien.AODRunSummary
		PeriodFiles int
		PeriodSize  uint64
	}
	err = r.db.Raw(`
		WITH runs AS (
			SELECT COALESCE(file.value ->> 'LHCPeriod', '') AS lhc_period,
				COALESCE(CAST(file.value ->> 'RunNumber' AS NUMERIC), 0) AS run_number,
				COUNT(*) AS file_count, SUM(COALESCE(CAST(file.value ->> 'Size' AS NUMERIC), 0)) AS total_size
			FROM training_datasets CROSS JOIN `+r.aodFileRows()+` AS file
			WHERE training_datasets.id = ?
			GROUP BY lhc_period, run_number
		)
		SELECT runs.*,
			SUM(file_count) OVER (PARTITION BY lhc_period) AS period_files,
			SUM(total_size) OVER (PARTITION BY lhc_period) AS period_size
		FROM runs ORDER BY lhc_period, run_number LIMIT ? OFFSET ?`,
		id, TrainingDatasetRunPageSize+1, (max(page, 1)-1)*TrainingDatasetRunPageSize).
		Scan(&runs).Error
	if err != nil {
		return details, err
	}
	details.HasNext = len(runs) > TrainingDatasetRunPageSize
	for _, run := range runs[:min(len(runs), TrainingDatasetRunPageSize)] {
		last := len(details.Periods) - 1
		if last < 0 || details.Periods[last].LHCPeriod != run.LHCPeriod {
			details.Periods = append(details.Periods, jalien.AODPeriodSummary{
				LHCPeriod: run.LHCPeriod, FileCount: run.PeriodFiles, TotalSize: run.PeriodSize,
			})
			last++
		}
		details.Periods[last].Runs = append(details.Periods[last].Runs, run.AODRunSummary)
	}
	return details, nil
}

func (r *trainingDatasetRepository) aodFileRows() string {
	// The JSON serializer stores an array in a text column. SQLite is used
	// by the handler integration tests.
	if r.db.Dialector.Name() == "sqlite" {
		return "json_each(NULLIF(training_datasets.aod_files, 'null'))"
	}
	return "json_array_elements(CAST(NULLIF(training_datasets.aod_files, 'null') AS json))"
}

func (r *trainingDatasetRepository) Delete(userId uint, id uint) error {
	return r.db.Where("\"user_id\" = ?", userId).Delete(&models.TrainingDataset{}, id).Error
}

type MockTrainingDatasetRepository struct {
	mock.Mock
}

func NewMockTrainingDatasetRepository() *MockTrainingDatasetRepository {
	return &MockTrainingDatasetRepository{}
}

func (m *MockTrainingDatasetRepository) Create(trainingDataset *models.TrainingDataset) error {
	args := m.Called(trainingDataset)
	return args.Error(0)
}

func (m *MockTrainingDatasetRepository) GetAll() ([]models.TrainingDataset, error) {
	args := m.Called()
	return args.Get(0).([]models.TrainingDataset), args.Error(1)
}

func (m *MockTrainingDatasetRepository) GetAllUser(userId uint) ([]models.TrainingDataset, error) {
	args := m.Called(userId)
	return args.Get(0).([]models.TrainingDataset), args.Error(1)
}

func (m *MockTrainingDatasetRepository) GetByID(id uint) (*models.TrainingDataset, error) {
	args := m.Called()
	return args.Get(0).(*models.TrainingDataset), args.Error(1)
}

func (m *MockTrainingDatasetRepository) Delete(userId uint, id uint) error {
	args := m.Called()
	return args.Error(0)
}

func (m *MockTrainingDatasetRepository) List(query TrainingDatasetListQuery) (TrainingDatasetPage, error) {
	args := m.Called(query)
	return args.Get(0).(TrainingDatasetPage), args.Error(1)
}

func (m *MockTrainingDatasetRepository) Details(id uint, page int) (TrainingDatasetDetails, error) {
	args := m.Called(id, page)
	return args.Get(0).(TrainingDatasetDetails), args.Error(1)
}

func (m *MockTrainingDatasetRepository) OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error) {
	args := m.Called(search, selected)
	return args.Get(0).([]TrainingTaskFilterChoice), args.Error(1)
}
