package service_test

import (
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/db/repository"
	"github.com/mytkom/AliceTraINT/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

type trainingMachineServiceTestUtils struct {
	TMRepo *repository.MockTrainingMachineRepository
	Hasher *service.MockHasher
}

func newTrainingMachineService() (*service.TrainingMachineService, *trainingMachineServiceTestUtils) {
	tmRepo := repository.NewMockTrainingMachineRepository()
	hasher := service.NewMockHasher()

	return service.NewTrainingMachineService(&repository.RepositoryContext{
			TrainingMachine: tmRepo,
		}, hasher), &trainingMachineServiceTestUtils{
			TMRepo: tmRepo,
			Hasher: hasher,
		}
}

func TestTrainingMachineService_Create(t *testing.T) {
	// Arrange
	tmService, ut := newTrainingMachineService()
	userId := uint(1)
	tm := models.TrainingMachine{
		Name:           "awm1",
		UserId:         userId,
		LastActivityAt: time.Now(),
	}
	ut.TMRepo.On("Create", mock.Anything).Return(nil)
	ut.Hasher.On("GenerateKey").Return("secret", nil)
	ut.Hasher.On("HashKey", "secret").Return("secretHashed", nil)

	// Act
	secretKey, err := tmService.Create(&tm)

	// Assert
	assert.NoError(t, err)
	ut.Hasher.AssertCalled(t, "GenerateKey")
	ut.Hasher.AssertCalled(t, "HashKey", "secret")
	ut.TMRepo.AssertCalled(t, "Create", &tm)
	assert.Equal(t, "secret", secretKey)
	assert.Equal(t, "secretHashed", tm.SecretKeyHashed)
}
