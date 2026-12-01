package repository

import (
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/stretchr/testify/mock"
	"gorm.io/gorm"
)

type TrainingMachineListQuery struct {
	Name, Sort string
	OwnerID    uint
}

type TrainingMachineRepository interface {
	Create(trainingMachine *models.TrainingMachine) error
	GetByID(id uint) (*models.TrainingMachine, error)
	GetAll() ([]models.TrainingMachine, error)
	GetAllUser(userId uint) ([]models.TrainingMachine, error)
	List(query TrainingMachineListQuery) ([]models.TrainingMachine, error)
	OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error)
	Update(tm *models.TrainingMachine) error
	Delete(userId uint, id uint) error
}

type trainingMachineRepository struct {
	db *gorm.DB
}

func NewTrainingMachineRepository(db *gorm.DB) TrainingMachineRepository {
	return &trainingMachineRepository{db: db}
}

func (r *trainingMachineRepository) Create(trainingMachine *models.TrainingMachine) error {
	return r.db.Create(trainingMachine).Error
}

func (r *trainingMachineRepository) withDependencies() *gorm.DB {
	return r.db.Joins("User")
}

func (r *trainingMachineRepository) GetByID(id uint) (*models.TrainingMachine, error) {
	var trainingTask models.TrainingMachine
	if err := r.withDependencies().First(&trainingTask, id).Error; err != nil {
		return nil, err
	}
	return &trainingTask, nil
}

func (r *trainingMachineRepository) GetAll() ([]models.TrainingMachine, error) {
	var trainingTasks []models.TrainingMachine
	if err := r.withDependencies().Order("\"last_activity_at\" desc").Find(&trainingTasks).Error; err != nil {
		return nil, err
	}
	return trainingTasks, nil
}

func (r *trainingMachineRepository) GetAllUser(userId uint) ([]models.TrainingMachine, error) {
	var trainingTasks []models.TrainingMachine
	if err := r.withDependencies().Order("\"last_activity_at\" desc").Find(&trainingTasks, r.db.Where(&models.TrainingMachine{UserId: userId})).Error; err != nil {
		return nil, err
	}
	return trainingTasks, nil
}

func (r *trainingMachineRepository) List(query TrainingMachineListQuery) ([]models.TrainingMachine, error) {
	db := r.withDependencies().Omit("SecretKeyHashed")
	if query.Name != "" {
		db = db.Where("LOWER(training_machines.name) LIKE LOWER(?) ESCAPE '!'", taskListPattern(query.Name))
	}
	if query.OwnerID != 0 {
		db = db.Where("training_machines.user_id = ?", query.OwnerID)
	}

	order := "training_machines.last_activity_at DESC"
	switch query.Sort {
	case "newest":
		order = "training_machines.created_at DESC"
	case "oldest":
		order = "training_machines.created_at ASC"
	case "updated":
		order = "training_machines.updated_at DESC"
	case "name-asc":
		order = "LOWER(training_machines.name) ASC"
	case "name-desc":
		order = "LOWER(training_machines.name) DESC"
	}
	var machines []models.TrainingMachine
	err := db.Order(order).Order("training_machines.id ASC").Find(&machines).Error
	return machines, err
}

func (r *trainingMachineRepository) OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error) {
	db := r.db.Table("users").Select("id, " + ownerFilterLabel + " AS name").
		Where("users.deleted_at IS NULL").
		Where("EXISTS (SELECT 1 FROM training_machines WHERE training_machines.user_id = users.id AND training_machines.deleted_at IS NULL)")
	return listFilterChoices(db, ownerFilterLabel, search, selected)
}

func (r *trainingMachineRepository) Update(tm *models.TrainingMachine) error {
	return r.db.Save(tm).Error
}

func (r *trainingMachineRepository) Delete(userId uint, id uint) error {
	return r.db.Where("\"user_id\" = ?", userId).Delete(&models.TrainingMachine{}, id).Error
}

type MockTrainingMachineRepository struct {
	mock.Mock
}

func NewMockTrainingMachineRepository() *MockTrainingMachineRepository {
	return &MockTrainingMachineRepository{}
}

func (m *MockTrainingMachineRepository) Create(trainingMachine *models.TrainingMachine) error {
	args := m.Called(trainingMachine)
	return args.Error(0)
}

func (m *MockTrainingMachineRepository) GetAll() ([]models.TrainingMachine, error) {
	args := m.Called()

	if args.Error(1) != nil {
		return nil, args.Error(1)
	}

	return args.Get(0).([]models.TrainingMachine), args.Error(1)
}

func (m *MockTrainingMachineRepository) GetAllUser(userId uint) ([]models.TrainingMachine, error) {
	args := m.Called(userId)
	return args.Get(0).([]models.TrainingMachine), args.Error(1)
}

func (m *MockTrainingMachineRepository) List(query TrainingMachineListQuery) ([]models.TrainingMachine, error) {
	args := m.Called(query)
	return args.Get(0).([]models.TrainingMachine), args.Error(1)
}

func (m *MockTrainingMachineRepository) OwnerChoices(search string, selected uint) ([]TrainingTaskFilterChoice, error) {
	args := m.Called(search, selected)
	return args.Get(0).([]TrainingTaskFilterChoice), args.Error(1)
}

func (m *MockTrainingMachineRepository) GetByID(id uint) (*models.TrainingMachine, error) {
	args := m.Called(id)
	return args.Get(0).(*models.TrainingMachine), args.Error(1)
}

func (m *MockTrainingMachineRepository) Update(tm *models.TrainingMachine) error {
	args := m.Called(tm)
	return args.Error(0)
}

func (m *MockTrainingMachineRepository) Delete(userId uint, id uint) error {
	args := m.Called(userId, id)
	return args.Error(0)
}
