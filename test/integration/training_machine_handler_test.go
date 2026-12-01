package integration_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTrainingMachineHandler_Index(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	req, err := http.NewRequest("GET", "/training-machines", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "<h1>Training machines</h1>")
}

func TestTrainingMachineHandler_List(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingMachine := &models.TrainingMachine{
		Name:   "Machine 1",
		UserId: user.ID,
	}
	ut.Hasher.On("GenerateKey").Return("secret", nil)
	ut.Hasher.On("HashKey", mock.Anything).Return("secret", nil)
	assert.NoError(t, ut.TrainingMachine.Create(trainingMachine))

	req, err := http.NewRequest("GET", "/training-machines/list", nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Machine 1")
}

func TestTrainingMachineHandler_ListOrder(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()
	owner := &models.User{CernPersonId: "12345", Username: "owner"}
	require.NoError(t, ut.User.Create(owner))
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{"Beta", "alpha", "Gamma"} {
		machine := &models.TrainingMachine{
			Model: gorm.Model{CreatedAt: day.AddDate(0, 0, i), UpdatedAt: day.AddDate(0, 0, 4-i)},
			Name:  name, UserId: owner.ID, LastActivityAt: day,
		}
		if i == 1 {
			machine.LastActivityAt = day.AddDate(0, 1, 0)
		}
		require.NoError(t, ut.TrainingMachine.Create(machine))
	}
	for sort, names := range map[string][]string{
		"activity": {"alpha", "Gamma", "Beta"}, "unknown": {"alpha", "Gamma", "Beta"},
		"newest": {"Gamma", "alpha", "Beta"}, "oldest": {"Beta", "alpha", "Gamma"},
		"updated": {"Beta", "alpha", "Gamma"}, "name-asc": {"alpha", "Beta", "Gamma"},
		"name-desc": {"Gamma", "Beta", "alpha"},
	} {
		t.Run(sort, func(t *testing.T) {
			req := newRequest(t, "GET", "/training-machines/list?sort="+sort, nil, "")
			HTMXReq(req)
			rr := addSessionCookie(t, ut.Auth, req, owner.ID)
			ut.Router.ServeHTTP(rr, req)
			require.Equal(t, http.StatusOK, rr.Code)
			previous := -1
			for _, name := range names {
				index := strings.Index(rr.Body.String(), ">"+name+"</a>")
				require.Greater(t, index, previous)
				previous = index
			}
		})
	}
}

func TestTrainingMachineHandler_Show(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingMachine := &models.TrainingMachine{
		Name:            "Machine 1",
		UserId:          user.ID,
		SecretKeyHashed: "secret",
		LastActivityAt:  time.Now(),
	}
	assert.NoError(t, ut.TrainingMachine.Create(trainingMachine))

	req, err := http.NewRequest("GET", fmt.Sprintf("/training-machines/%d", trainingMachine.ID), nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Machine 1")
}

func TestTrainingMachineHandler_New(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	req, err := http.NewRequest("GET", "/training-machines/new", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Register New Training Machine!")
}

func TestTrainingMachineHandler_Create(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingMachine := models.TrainingMachine{
		Name:   "New Machine",
		UserId: user.ID,
	}
	ut.Hasher.On("GenerateKey").Return("secret", nil)
	ut.Hasher.On("HashKey", mock.Anything).Return("secret", nil)
	body, err := json.Marshal(trainingMachine)
	assert.NoError(t, err)

	req, err := http.NewRequest("POST", "/training-machines", bytes.NewReader(body))
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, "SecretKey")
}

func TestTrainingMachineHandler_Delete(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingMachine := &models.TrainingMachine{
		Name:   "Machine to Delete",
		UserId: user.ID,
	}
	ut.Hasher.On("GenerateKey").Return("secret", nil)
	ut.Hasher.On("HashKey", mock.Anything).Return("secret", nil)
	assert.NoError(t, ut.TrainingMachine.Create(trainingMachine))

	req, err := http.NewRequest("DELETE", fmt.Sprintf("/training-machines/%d", trainingMachine.ID), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "true", rr.Header().Get("HX-Refresh"))

	deletedMachine, err := ut.TrainingMachine.GetByID(trainingMachine.ID)
	assert.Error(t, err)
	assert.Nil(t, deletedMachine)
}

func TestTrainingMachineHandler_DeleteOtherUsersMachineIsForbidden(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	owner := &models.User{CernPersonId: "1", Username: "owner", Email: "owner@example.com"}
	other := &models.User{CernPersonId: "2", Username: "other", Email: "other@example.com"}
	require.NoError(t, ut.User.Create(owner))
	require.NoError(t, ut.User.Create(other))
	machine := &models.TrainingMachine{Name: "Owned machine", UserId: owner.ID}
	require.NoError(t, ut.TrainingMachine.Create(machine))

	for id, status := range map[uint]int{machine.ID: http.StatusForbidden, machine.ID + 1: http.StatusNotFound} {
		req := newRequest(t, "DELETE", fmt.Sprintf("/training-machines/%d", id), nil, "")
		HTMXReq(req)
		rr := addSessionCookie(t, ut.Auth, req, other.ID)
		ut.Router.ServeHTTP(rr, req)
		assert.Equal(t, status, rr.Code)
	}
	_, err := ut.TrainingMachine.GetByID(machine.ID)
	assert.NoError(t, err)
}

func TestTrainingMachineHandler_Index_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-machines", nil)
}
func TestTrainingMachineHandler_List_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-machines/list", nil)
}

func TestTrainingMachineHandler_Show_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-machines/1", nil)
}

func TestTrainingMachineHandler_New_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-machines/new", nil)
}

func TestTrainingMachineHandler_Create_Unauthorized(t *testing.T) {
	trainingMachine := models.TrainingMachine{
		Name:   "New Machine",
		UserId: 1, // Arbitrary user ID
	}
	body, err := json.Marshal(trainingMachine)
	assert.NoError(t, err)

	testUnauthorized(t, "POST", "/training-machines", body)
}
func TestTrainingMachineHandler_Delete_Unauthorized(t *testing.T) {
	testUnauthorized(t, "DELETE", "/training-machines/1", nil)
}
