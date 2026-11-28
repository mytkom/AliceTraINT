package repository_test

import (
	"database/sql/driver"
	"encoding/json"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/mytkom/AliceTraINT/internal/jalien"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func marshalAODFiles(t *testing.T, dataset *models.TrainingDataset) string {
	bytes, err := json.Marshal(dataset.AODFiles)
	assert.NoError(t, err)
	return string(bytes)
}

func TestTrainingDatasetRepository_Create(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingDatasetRepo := repository.NewTrainingDatasetRepository(db)

	trainingDataset := &models.TrainingDataset{
		Name: "fbw",
		AODFiles: []jalien.AODFile{
			{
				Name:      "AO2D.root",
				Path:      "/alice/sim/2024/LHC24f3/0/654324/AOD/013",
				Size:      3000000000,
				LHCPeriod: "LHC24f3",
				RunNumber: 654324,
				AODNumber: 13,
			},
		},
		UserId: 1,
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "training_datasets" (.+) RETURNING "id"`).
		WithArgs(AnyTime(), AnyTime(), AnyTime(), trainingDataset.Name, marshalAODFiles(t, trainingDataset), false, AnyTime(), AnyTime(), 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := trainingDatasetRepo.Create(trainingDataset)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingDatasetRepository_GetAll(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingDatasetRepo := repository.NewTrainingDatasetRepository(db)

	trainingDatasets := []models.TrainingDataset{
		{
			Name: "fbw2",
			AODFiles: []jalien.AODFile{
				{
					Name:      "AO2D.root",
					Path:      "/alice/sim/2024/LHC24f3/0/654324/AOD/013",
					Size:      3000000000,
					LHCPeriod: "LHC24f3",
					RunNumber: 654324,
					AODNumber: 12,
				},
			},
		},
		{
			Name: "fbw",
			AODFiles: []jalien.AODFile{
				{
					Name:      "AO2D.root",
					Path:      "/alice/sim/2024/LHC24f3/0/654324/AOD/013",
					Size:      3000000000,
					LHCPeriod: "LHC24f3",
					RunNumber: 654324,
					AODNumber: 13,
				},
			},
		},
	}

	rows := sqlmock.NewRows([]string{"id", "name", "aod_files"})

	for i, dataset := range trainingDatasets {
		rows = rows.AddRow(i+1, dataset.Name, marshalAODFiles(t, &dataset))
	}

	mock.ExpectQuery("SELECT (.*) FROM \"training_datasets\" LEFT JOIN \"users\" (.*) ORDER BY \"training_datasets\".\"created_at\" desc").
		WillReturnRows(rows)

	trainingDatasets, err := trainingDatasetRepo.GetAll()
	assert.NoError(t, err)
	assert.Len(t, trainingDatasets, 2)
	assert.Equal(t, "fbw2", trainingDatasets[0].Name)
	assert.Equal(t, uint64(12), trainingDatasets[0].AODFiles[0].AODNumber)
	assert.Equal(t, "fbw", trainingDatasets[1].Name)
	assert.Equal(t, uint64(13), trainingDatasets[1].AODFiles[0].AODNumber)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingDatasetRepository_GetById(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingDatasetRepo := repository.NewTrainingDatasetRepository(db)

	mockTrainingDataset := &models.TrainingDataset{
		Name: "fbw2",
		AODFiles: []jalien.AODFile{
			{
				Name:      "AO2D.root",
				Path:      "/alice/sim/2024/LHC24f3/0/654324/AOD/013",
				Size:      3000000000,
				LHCPeriod: "LHC24f3",
				RunNumber: 654324,
				AODNumber: 12,
			},
		},
	}

	rows := sqlmock.NewRows([]string{"id", "name", "aod_files"})
	rows = rows.AddRow(1, mockTrainingDataset.Name, marshalAODFiles(t, mockTrainingDataset))

	mock.ExpectQuery("SELECT (.+) FROM \"training_datasets\" LEFT JOIN \"users\" (.+) WHERE \"training_datasets\".\"id\" = (.+) ORDER BY \"training_datasets\".\"created_at\" desc(.+)LIMIT (.+)").
		WillReturnRows(rows)

	trainingDataset, err := trainingDatasetRepo.GetByID(3)
	assert.NoError(t, err)
	assert.Equal(t, "fbw2", trainingDataset.Name)
	assert.Equal(t, uint64(12), trainingDataset.AODFiles[0].AODNumber)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingDatasetRepository_Delete(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingDatasetRepo := repository.NewTrainingDatasetRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec("UPDATE \"training_datasets\" SET \"deleted_at\"=(.+) WHERE \"user_id\" = (.+) AND \"training_datasets\".\"id\" = (.+) AND \"training_datasets\".\"deleted_at\" IS NULL").WithArgs(AnyTime(), 1, 1).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := trainingDatasetRepo.Delete(1, 1)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingDatasetRepository_ListBounds(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	repo := repository.NewTrainingDatasetRepository(db)
	from := time.Date(2024, 11, 20, 0, 0, 0, 0, time.UTC)
	before := from.AddDate(0, 0, 1)
	rows := sqlmock.NewRows([]string{"id", "name"})
	for id := 26; id <= 51; id++ {
		rows.AddRow(id, "Data")
	}
	mock.ExpectQuery(`SELECT training_datasets.id, training_datasets.name, training_datasets.user_id, training_datasets.created_at, training_datasets.updated_at,"User"."id" AS "User__id".*FROM "training_datasets" LEFT JOIN "users".*WHERE .*LOWER\(training_datasets.name\) LIKE LOWER\(\$1\) ESCAPE '!'.*training_datasets.user_id = \$2.*training_datasets.created_at >= \$3.*training_datasets.created_at < \$4.*EXISTS \(SELECT 1 FROM json_array_elements.* AS file WHERE LOWER\(file.value ->> 'LHCPeriod'\) = LOWER\(\$5\).*CAST\(\$6 AS NUMERIC\).*"training_datasets"."deleted_at" IS NULL ORDER BY "training_datasets"."created_at","training_datasets"."id" LIMIT \$7 OFFSET \$8`).
		WithArgs("%x!_!%%", 7, from, before, "lhc24f3", "523397", 26, 25).WillReturnRows(rows)
	args := make([]driver.Value, 0, 27)
	for id := 26; id <= 50; id++ {
		args = append(args, id)
	}
	args = append(args, "lhc24f3", 3)
	mock.ExpectQuery(`WITH periods AS .*json_array_elements.*WHERE training_datasets.id IN .*FROM previews WHERE period_number <= \$27 ORDER BY dataset_id, period_number`).
		WithArgs(args...).WillReturnRows(sqlmock.NewRows([]string{
		"dataset_id", "lhc_period", "file_count", "total_size", "dataset_files", "dataset_size", "period_count",
	}).AddRow(26, "LHC24f3", 2, 30, 10, 100, 5))

	page, err := repo.List(repository.TrainingDatasetListQuery{
		Name: "x_%", Period: "lhc24f3", Run: "523397", OwnerID: 7, CreatedFrom: from, CreatedBefore: before, Sort: "oldest", Page: 2,
	})
	require.NoError(t, err)
	require.Len(t, page.Datasets, 25)
	assert.True(t, page.HasNext)
	first := page.Datasets[0]
	assert.Equal(t, uint(26), first.ID)
	assert.Empty(t, first.AODFiles)
	assert.Equal(t, 10, first.FileCount)
	assert.Equal(t, uint64(100), first.TotalSize)
	assert.Equal(t, 2, first.ExtraPeriods)
	assert.Equal(t, []jalien.AODPeriodSummary{{LHCPeriod: "LHC24f3", FileCount: 2, TotalSize: 30}}, first.Periods)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingDatasetRepository_DetailBounds(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	repo := repository.NewTrainingDatasetRepository(db)
	mock.ExpectQuery(`SELECT training_datasets.id, training_datasets.name, training_datasets.user_id, training_datasets.created_at, training_datasets.updated_at,"User"."id" AS "User__id".*WHERE "training_datasets"."id" = \$1 AND "training_datasets"."deleted_at" IS NULL.*LIMIT \$2`).
		WithArgs(7, 1).WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(7, "Data"))
	rows := sqlmock.NewRows([]string{"lhc_period", "run_number", "file_count", "total_size", "period_files", "period_size"})
	for run := 51; run <= 101; run++ {
		rows.AddRow("LHC24f3", run, 2, 30, 250, 3750)
	}
	mock.ExpectQuery(`WITH runs AS .*json_array_elements.*WHERE training_datasets.id = \$1.*FROM runs ORDER BY lhc_period, run_number LIMIT \$2 OFFSET \$3`).
		WithArgs(7, 51, 50).WillReturnRows(rows)

	details, err := repo.Details(7, 2)
	require.NoError(t, err)
	assert.True(t, details.HasNext)
	assert.Empty(t, details.Dataset.AODFiles)
	require.Len(t, details.Periods, 1)
	assert.Equal(t, 250, details.Periods[0].FileCount)
	assert.Equal(t, uint64(3750), details.Periods[0].TotalSize)
	require.Len(t, details.Periods[0].Runs, 50)
	assert.Equal(t, uint64(51), details.Periods[0].Runs[0].RunNumber)
	assert.Equal(t, uint64(100), details.Periods[0].Runs[49].RunNumber)
	assert.NoError(t, mock.ExpectationsWereMet())
}
