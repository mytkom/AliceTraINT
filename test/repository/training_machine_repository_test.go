package repository_test

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/stretchr/testify/assert"
)

func TestTrainingMachineRepository_Create(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingMachineRepo := repository.NewTrainingMachineRepository(db)

	trainingMachine := &models.TrainingMachine{
		Name:            "m1",
		LastActivityAt:  time.Now(),
		SecretKeyHashed: "salt:secret",
		UserId:          1,
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "training_machines" (.+) RETURNING "id"`).
		WithArgs(AnyTime(), AnyTime(), AnyTime(), trainingMachine.Name, trainingMachine.LastActivityAt, trainingMachine.SecretKeyHashed, trainingMachine.UserId).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := trainingMachineRepo.Create(trainingMachine)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingMachineRepository_GetById(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingMachineRepo := repository.NewTrainingMachineRepository(db)

	trainingMachine := &models.TrainingMachine{
		Name:            "m1",
		LastActivityAt:  time.Now(),
		SecretKeyHashed: "salt:secret",
		UserId:          1,
	}

	rows := sqlmock.NewRows([]string{"id", "name", "last_activity_at", "secret_key_hashed", "user_id"})
	rows = rows.AddRow(1, trainingMachine.Name, trainingMachine.LastActivityAt, trainingMachine.SecretKeyHashed, trainingMachine.UserId)

	mock.ExpectQuery("SELECT (.+) FROM \"training_machines\" LEFT JOIN \"users\" (.+) WHERE \"training_machines\".\"id\" = (.+) LIMIT (.+)").
		WillReturnRows(rows)

	trainingDataset, err := trainingMachineRepo.GetByID(3)
	assert.NoError(t, err)
	assert.Equal(t, "m1", trainingDataset.Name)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingMachineRepository_Delete(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()

	trainingMachineRepo := repository.NewTrainingMachineRepository(db)

	mock.ExpectQuery(`SELECT "user_id" FROM "training_machines" WHERE id = \$1 AND "training_machines"."deleted_at" IS NULL`).
		WithArgs(1).WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(1))
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "training_machines" SET "deleted_at"=(.+) WHERE user_id = (.+) AND "training_machines"."id" = (.+) AND "training_machines"."deleted_at" IS NULL`).WithArgs(AnyTime(), 1, 1).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := trainingMachineRepo.Delete(1, 1)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestTrainingMachineRepository_Update(t *testing.T) {
	db, mock, cleanup := setupTestDB(t)
	defer cleanup()
	trainingMachineRepo := repository.NewTrainingMachineRepository(db)
	trainingMachine := &models.TrainingMachine{
		Name:            "LHC24b1b undersampling",
		UserId:          1,
		SecretKeyHashed: "salt:secret",
		LastActivityAt:  time.Now(),
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "training_machines" (.+) RETURNING "id"`).
		WithArgs(AnyTime(), AnyTime(), AnyTime(), trainingMachine.Name, trainingMachine.LastActivityAt, trainingMachine.SecretKeyHashed, trainingMachine.UserId).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()
	err := trainingMachineRepo.Update(trainingMachine)
	assert.NoError(t, err)
	assert.NoError(t, mock.ExpectationsWereMet())
}
