package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mytkom/AliceTraINT/internal/ccdb"
	"github.com/mytkom/AliceTraINT/internal/db/models"
	"github.com/mytkom/AliceTraINT/internal/jalien"
	"github.com/mytkom/AliceTraINT/internal/monalisa"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTrainingDatasetHandler_Index(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	req, err := http.NewRequest("GET", "/training-datasets", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Training Datasets")
}

func TestTrainingDatasetHandler_List_All(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1", Email: "1@gmail.com"}
	assert.NoError(t, ut.User.Create(user))

	otherUser := &models.User{CernPersonId: "123456", Username: "user12", Email: "2@gmail.com"}
	assert.NoError(t, ut.User.Create(otherUser))

	datasets := []models.TrainingDataset{
		{Name: "LHC24b1b", UserId: user.ID, AODFiles: []jalien.AODFile{}},
		{Name: "LHC24b1b2", UserId: otherUser.ID, AODFiles: []jalien.AODFile{}},
	}
	for _, dataset := range datasets {
		assert.NoError(t, ut.TrainingDataset.Create(&dataset))
	}

	req, err := http.NewRequest("GET", "/training-datasets/list", nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "LHC24b1b")
	assert.Contains(t, rr.Body.String(), "LHC24b1b2")
}

func TestTrainingDatasetHandler_List_UserScoped(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1", Email: "1@gmail.com"}
	assert.NoError(t, ut.User.Create(user))

	otherUser := &models.User{CernPersonId: "123456", Username: "user12", Email: "2@gmail.com"}
	assert.NoError(t, ut.User.Create(otherUser))

	datasets := []models.TrainingDataset{
		{Name: "LHC24b1b", UserId: user.ID, AODFiles: []jalien.AODFile{}},
		{Name: "LHC24b1b2", UserId: otherUser.ID, AODFiles: []jalien.AODFile{}},
	}
	for _, dataset := range datasets {
		assert.NoError(t, ut.TrainingDataset.Create(&dataset))
	}

	req, err := http.NewRequest("GET", "/training-datasets/list?userScoped=on", nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "LHC24b1b")
	assert.NotContains(t, rr.Body.String(), "LHC24b1b2")
}

func TestTrainingDatasetHandler_ListFiltersAndPages(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "data-user", FirstName: "Casey", FamilyName: "Tester"}
	other := &models.User{CernPersonId: "12346", Username: "other", Email: "other@example.com"}
	require.NoError(t, ut.User.Create(user))
	require.NoError(t, ut.User.Create(other))

	created := time.Date(2024, 11, 20, 0, 0, 0, 0, time.UTC)
	create := func(name string, owner uint, date time.Time) uint {
		t.Helper()
		dataset := models.TrainingDataset{Model: gorm.Model{CreatedAt: date}, Name: name, UserId: owner}
		require.NoError(t, ut.TrainingDataset.Create(&dataset))
		return dataset.ID
	}
	for i := 1; i <= 30; i++ {
		create(fmt.Sprintf("Literal _%% %02d", i), user.ID, created)
	}
	create("Literal fake", user.ID, created)
	create("Literal _% cutoff", user.ID, created.AddDate(0, 0, 1))
	create("Literal _% too early", user.ID, created.Add(-time.Second))
	create("Literal _% other owner", other.ID, created)
	archived := create("Literal _% archived", user.ID, created)
	require.NoError(t, ut.TrainingDataset.Delete(user.ID, archived))

	request := func(path string) string {
		t.Helper()
		req, err := http.NewRequest("GET", path, nil)
		require.NoError(t, err)
		if req.URL.Path == "/training-datasets/list" {
			HTMXReq(req)
		}
		rr := addSessionCookie(t, ut.Auth, req, user.ID)
		ut.Router.ServeHTTP(rr, req)
		require.Equal(t, http.StatusOK, rr.Code)
		return rr.Body.String()
	}
	filters := url.Values{
		"name": {"literal _%"}, "owner": {fmt.Sprint(user.ID)}, "sort": {"oldest"},
		"from": {"20/11/2024"}, "to": {"2024-11-21"},
	}
	path := "/training-datasets/list?"
	first := request(path + filters.Encode())
	assert.Equal(t, 25, strings.Count(first, "data-dataset-row"))
	assert.Contains(t, first, "Literal _% 01")
	assert.Contains(t, first, "Literal _% 25")
	assert.NotContains(t, first, "Literal _% 26")
	assert.NotContains(t, first, "other owner")
	assert.NotContains(t, first, "Literal fake")
	assert.Contains(t, first, "page=2&amp;sort=oldest&amp;to=21%2F11%2F2024")
	filters.Set("page", "2")
	second := request(path + filters.Encode())
	assert.Equal(t, 5, strings.Count(second, "data-dataset-row"))
	assert.Contains(t, second, "Literal _% 30")
	assert.NotContains(t, second, "archived")
	assert.NotContains(t, second, "cutoff")
	assert.NotContains(t, second, "too early")
	assert.NotContains(t, second, `rel="next"`)
	assert.Contains(t, second, `rel="prev"`)

	filters.Set("page", "500")
	assert.Contains(t, request(path+filters.Encode()), "First page")
	filters.Set("page", "99999999999999999999999999")
	filters.Set("sort", "invalid")
	fallback := request(path + filters.Encode())
	assert.Contains(t, fallback, "Literal _% 30")
	assert.NotContains(t, fallback, "Literal _% 01")
}

func TestTrainingDatasetHandler_OwnerChoices(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	for i := 0; i < 27; i++ {
		user := &models.User{
			CernPersonId: fmt.Sprint(i), Username: fmt.Sprintf("author%02d", i),
			FirstName: "Dataset", FamilyName: fmt.Sprintf("Creator %02d", i), Email: fmt.Sprintf("owner%d@example.com", i),
		}
		require.NoError(t, ut.User.Create(user))
		dataset := &models.TrainingDataset{Name: user.Username, UserId: user.ID}
		require.NoError(t, ut.TrainingDataset.Create(dataset))
	}
	unused := &models.User{CernPersonId: "unused", Username: "authorUnused", Email: "unused@example.com"}
	require.NoError(t, ut.User.Create(unused))
	archived := &models.TrainingDataset{Name: "Archived", UserId: unused.ID}
	require.NoError(t, ut.TrainingDataset.Create(archived))
	require.NoError(t, ut.TrainingDataset.Delete(unused.ID, archived.ID))

	request := func(query string) []map[string]any {
		t.Helper()
		req, err := http.NewRequest("GET", "/training-datasets/filter-choices/owner?q="+url.QueryEscape(query), nil)
		require.NoError(t, err)
		rr := addSessionCookie(t, ut.Auth, req, unused.ID)
		ut.Router.ServeHTTP(rr, req)
		require.Equal(t, http.StatusOK, rr.Code)
		var owners []map[string]any
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &owners))
		return owners
	}
	assert.Len(t, request("author"), 25)
	assert.Empty(t, request("authorunused"))
	owners := request("CREATOR 26")
	require.Len(t, owners, 1)
	assert.Equal(t, "Dataset Creator 26 (author26)", owners[0]["name"])
}

func TestTrainingDatasetHandler_Show(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1", Email: "1@gmail.com"}
	assert.NoError(t, ut.User.Create(user))

	otherUser := &models.User{CernPersonId: "123456", Username: "user12", Email: "2@gmail.com"}
	assert.NoError(t, ut.User.Create(otherUser))

	datasets := []models.TrainingDataset{
		{Name: "LHC24b1b", UserId: user.ID, AODFiles: []jalien.AODFile{}},
		{Name: "LHC24b1b2", UserId: otherUser.ID, AODFiles: []jalien.AODFile{}},
	}
	for _, dataset := range datasets {
		assert.NoError(t, ut.TrainingDataset.Create(&dataset))
	}

	req, err := http.NewRequest("GET", "/training-datasets/2", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "LHC24b1b2")
}

func TestTrainingDatasetHandler_ShowGroupedRunPages(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	owner := &models.User{CernPersonId: "12346", Username: "owner", Email: "owner@example.com"}
	require.NoError(t, ut.User.Create(user))
	require.NoError(t, ut.User.Create(owner))

	dataset := models.TrainingDataset{Name: "Grouped dataset", UserId: owner.ID}
	for run := uint64(100); run >= 50; run-- {
		dataset.AODFiles = append(dataset.AODFiles, jalien.AODFile{
			LHCPeriod: "LHC24f3", RunNumber: run, Size: 1000, Path: "unrendered/AO2D.root",
		})
	}
	dataset.AODFiles = append(dataset.AODFiles,
		jalien.AODFile{LHCPeriod: "LHC24f3", RunNumber: 100, Size: 1000},
		jalien.AODFile{LHCPeriod: "LHC25h3c", RunNumber: 100, Size: 3000},
	)
	require.NoError(t, ut.TrainingDataset.Create(&dataset))

	request := func(method, query string, status int) string {
		t.Helper()
		req, err := http.NewRequest(method, fmt.Sprintf("/training-datasets/%d%s", dataset.ID, query), nil)
		require.NoError(t, err)
		if method == "DELETE" {
			HTMXReq(req)
		}
		rr := addSessionCookie(t, ut.Auth, req, user.ID)
		ut.Router.ServeHTTP(rr, req)
		require.Equal(t, status, rr.Code)
		return rr.Body.String()
	}
	first := request("GET", "", http.StatusOK)
	assert.Equal(t, 50, strings.Count(first, "data-aod-run"))
	assert.Contains(t, first, "52 files")
	assert.Contains(t, first, "Run 50")
	assert.NotContains(t, first, "Run 100")
	assert.NotContains(t, first, "AO2D.root")
	assert.Contains(t, first, `rel="next"`)

	second := request("GET", "?page=2", http.StatusOK)
	assert.Equal(t, 2, strings.Count(second, "data-aod-run"))
	assert.Equal(t, 2, strings.Count(second, "Run 100"))
	assert.Contains(t, second, "52 files")
	assert.Contains(t, second, "2 files")
	assert.Contains(t, second, "LHC25h3c")
	assert.NotContains(t, second, `rel="next"`)
	assert.Contains(t, request("GET", "?page=3", http.StatusOK), "No runs on this page.")
	request("DELETE", "", http.StatusForbidden)
	request("GET", "", http.StatusOK)
	require.NoError(t, ut.TrainingDataset.Delete(owner.ID, dataset.ID))
	request("GET", "", http.StatusNotFound)
}

func TestTrainingDatasetHandler_Show_NotFound(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1", Email: "1@gmail.com"}
	assert.NoError(t, ut.User.Create(user))

	datasets := []models.TrainingDataset{
		{Name: "LHC24b1b", UserId: user.ID, AODFiles: []jalien.AODFile{}},
	}
	for _, dataset := range datasets {
		assert.NoError(t, ut.TrainingDataset.Create(&dataset))
	}

	req, err := http.NewRequest("GET", "/training-datasets/2", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
	assert.Contains(t, rr.Body.String(), "TrainingDataset not found")
}

func TestTrainingDatasetHandler_New(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	req, err := http.NewRequest("GET", "/training-datasets/new", nil)
	assert.NoError(t, err)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), "Create New Training Dataset")
}

type createTrainingDatasetPayload struct {
	Name     string
	AODFiles []jalien.AODFile
	UserId   uint
}

func mockDatasetTimestampRange(ut *IntegrationTestUtils, period string, minRun, maxRun uint64) {
	ut.Monalisa.On("GetRunList").Return(&monalisa.HyperloopRunList{
		TagToRuns: map[string][]uint64{
			period: {minRun, maxRun},
		},
	}, nil)
	ut.CCDB.On("GetRunInformation", minRun).Return(&ccdb.RunInformation{
		RunNumber: minRun,
		SOR:       uint64(time.Now().Add(-time.Hour).UnixMilli()),
		EOR:       uint64(time.Now().Add(-30 * time.Minute).UnixMilli()),
	}, nil).Once()
	ut.CCDB.On("GetRunInformation", maxRun).Return(&ccdb.RunInformation{
		RunNumber: maxRun,
		SOR:       uint64(time.Now().Add(-20 * time.Minute).UnixMilli()),
		EOR:       uint64(time.Now().UnixMilli()),
	}, nil).Once()
}

func TestTrainingDatasetHandler_Create_Failure(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	td := models.TrainingDataset{
		Name: "Unique Dataset Name",
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/alice/sim/2024/LHC24b1b/0/567454/AOD/002/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 2,
		}},
		UserId: 1,
	}
	assert.NoError(t, ut.TrainingDataset.Create(&td))

	tdSameName := createTrainingDatasetPayload{
		Name: "Unique Dataset Name",
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/alice/sim/2024/LHC24b1b/0/567456/AOD/002/AO2D.root",
			Size:      33425234,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567456,
			AODNumber: 2,
		}},
		UserId: 1,
	}
	body, err := json.Marshal(tdSameName)
	assert.NoError(t, err)

	mockDatasetTimestampRange(ut, "LHC24b1b", 567454, 567456)

	req, err := http.NewRequest("POST", "/training-datasets", bytes.NewReader(body))
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)

	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, "Name must be unique")
}

func TestTrainingDatasetHandler_Create(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingDataset := models.TrainingDataset{
		Name: "New Machine",
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/alice/sim/2024/LHC24b1b/0/567454/AOD/002/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 2,
		}},
		UserId: 1,
	}
	body, err := json.Marshal(trainingDataset)
	assert.NoError(t, err)

	mockDatasetTimestampRange(ut, "LHC24b1b", 567454, 567454)

	req, err := http.NewRequest("POST", "/training-datasets", bytes.NewReader(body))
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	responseBody := rr.Body.String()
	assert.Empty(t, responseBody)
	assert.Equal(t, "/training-datasets", rr.Header().Get("Hx-Redirect"))
}

func TestTrainingDatasetHandler_Delete(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	trainingDataset := models.TrainingDataset{
		Name: "New Machine",
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/alice/sim/2024/LHC24b1b/0/567454/AOD/002/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 2,
		}},
		UserId: 1, // Arbitrary user ID
	}
	assert.NoError(t, ut.TrainingDataset.Create(&trainingDataset))

	req, err := http.NewRequest("DELETE", fmt.Sprintf("/training-datasets/%d", trainingDataset.ID), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	_, err = ut.TrainingDataset.GetByID(trainingDataset.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestTrainingDatasetHandler_DeleteOtherUsersDatasetIsForbidden(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	owner := &models.User{CernPersonId: "1", Username: "owner", Email: "owner@example.com"}
	other := &models.User{CernPersonId: "2", Username: "other", Email: "other@example.com"}
	require.NoError(t, ut.User.Create(owner))
	require.NoError(t, ut.User.Create(other))
	dataset := models.TrainingDataset{Name: "Owned dataset", UserId: owner.ID}
	require.NoError(t, ut.TrainingDataset.Create(&dataset))

	for id, status := range map[uint]int{dataset.ID: http.StatusForbidden, dataset.ID + 1: http.StatusNotFound} {
		req, err := http.NewRequest("DELETE", fmt.Sprintf("/training-datasets/%d", id), nil)
		require.NoError(t, err)
		HTMXReq(req)
		rr := addSessionCookie(t, ut.Auth, req, other.ID)
		ut.Router.ServeHTTP(rr, req)
		assert.Equal(t, status, rr.Code)
	}
	_, err := ut.TrainingDataset.GetByID(dataset.ID)
	assert.NoError(t, err)
}

func TestTrainingDatasetHandler_RemovedDatasetNameCanBeReused(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "1", Username: "owner", Email: "owner@example.com"}
	require.NoError(t, ut.User.Create(user))
	removed := models.TrainingDataset{Name: "Reused name", UserId: user.ID}
	require.NoError(t, ut.TrainingDataset.Create(&removed))
	task := models.TrainingTask{Name: "Task", UserId: user.ID, TrainingDatasetId: removed.ID}
	require.NoError(t, ut.TrainingTask.Create(&task))

	duplicate := models.TrainingDataset{Name: "Reused name", UserId: user.ID}
	assert.ErrorIs(t, ut.TrainingDataset.Create(&duplicate), gorm.ErrDuplicatedKey)
	require.NoError(t, ut.TrainingDataset.Delete(user.ID, removed.ID))
	replacement := models.TrainingDataset{Name: "Reused name", UserId: user.ID}
	require.NoError(t, ut.TrainingDataset.Create(&replacement))

	// The task keeps its removed dataset, marked so it is not mistaken for the replacement.
	req, err := http.NewRequest("GET", "/training-tasks/list", nil)
	require.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)
	ut.Router.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
	assert.Contains(t, rr.Body.String(), `<td class="task-dataset-deleted">Reused name (removed)</td>`)
	assert.NotContains(t, rr.Body.String(), fmt.Sprintf(`href="/training-datasets/%d"`, replacement.ID))
}

func TestTrainingDatasetHandler_ExploreDirectory_Success(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("ListAndParseDirectory", path).Return(&jalien.DirectoryContents{
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/some/path/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 2,
		}},
		OtherFiles: []jalien.File{{
			Name: "other_file.ext",
			Path: "some/path/other_file.ext",
			Size: 4096,
		}},
		Subdirs: []jalien.Dir{
			{
				Name: "subdir1",
				Path: "/some/path/subdir1",
			},
			{
				Name: "subdir2",
				Path: "/some/path/subdir2",
			},
		},
	}, nil)

	req, err := http.NewRequest("GET", fmt.Sprintf("/training-datasets/explore-directory?path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, "/some/path")
	assert.Contains(t, responseBody, "subdir1")
	assert.Contains(t, responseBody, "subdir2")
	assert.NotContains(t, responseBody, "LHC24b1b")
	assert.NotContains(t, responseBody, "AO2D.root")
	assert.NotContains(t, responseBody, "other_file.ext")
}

func TestTrainingDatasetHandler_ExploreDirectory_JAlienError(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("ListAndParseDirectory", path).Return(nil, errors.New("cannot obtain directory contents"))

	req, err := http.NewRequest("GET", fmt.Sprintf("/training-datasets/explore-directory?path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, `"JAlien" external service is unreachable`)
}

func TestTrainingDatasetHandler_ExploreDirectory_JAlienUnreachable(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("ListAndParseDirectory", path).Return(nil, NewMockTimeoutError())

	req, err := http.NewRequest("GET", fmt.Sprintf("/training-datasets/explore-directory?path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, `"JAlien" external service is unreachable`)
}

func TestTrainingDatasetHandler_FindAods_Success(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("FindAODFiles", path).Return([]jalien.AODFile{
		{
			Name:      "AO2D.root",
			Path:      "/some/path/001/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 1,
		},
		{
			Name:      "AO2D.root",
			Path:      "/some/path/002/AO2D.root",
			Size:      10000000,
			LHCPeriod: "LHC24c1",
			RunNumber: 567451,
			AODNumber: 2,
		},
	}, nil)

	req, err := http.NewRequest("POST", fmt.Sprintf("/training-datasets/drafts?initial=search&path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, "LHC24b1b")
	assert.Contains(t, responseBody, "567454")
	assert.Contains(t, responseBody, "LHC24c1")
	assert.Contains(t, responseBody, "567451")
}

func TestTrainingDatasetHandler_BrowserPagesReuseSearch(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	other := &models.User{CernPersonId: "12346", Username: "user2", Email: "other@example.com"}
	require.NoError(t, ut.User.Create(user))
	require.NoError(t, ut.User.Create(other))

	const path = "/some/path"
	files := make([]jalien.AODFile, 0, 103)
	for i := 102; i >= 0; i-- {
		files = append(files, jalien.AODFile{Path: fmt.Sprintf("%s/%03d/AO2D.root", path, i), Size: 1024})
	}
	ut.JAliEn.On("FindAODFiles", path).Return(files, nil).Once()

	request := func(method, route string, values url.Values, owner uint, status int) []byte {
		t.Helper()
		var body []byte
		if method == "PATCH" {
			var err error
			body, err = json.Marshal(map[string]string{"action": values.Get("action"), "file": values.Get("file")})
			require.NoError(t, err)
		}
		req, err := http.NewRequest(method, "/training-datasets/"+route+"?"+values.Encode(), bytes.NewReader(body))
		require.NoError(t, err)
		if method == "PATCH" {
			req.Header.Set("Content-Type", "application/json")
		}
		HTMXReq(req)
		rr := addSessionCookie(t, ut.Auth, req, owner)
		ut.Router.ServeHTTP(rr, req)
		require.Equal(t, status, rr.Code, rr.Body.String())
		return rr.Body.Bytes()
	}

	type page struct {
		Files                []jalien.AODFile
		Count, Number, Pages int
		Size                 string
	}
	var response struct {
		Draft               string
		Available, Selected page
	}
	require.NoError(t, json.Unmarshal(request("POST", "drafts", url.Values{"initial": {"search"}, "path": {path}}, user.ID, http.StatusCreated), &response))
	require.NotEmpty(t, response.Draft)
	require.Len(t, response.Available.Files, 50)
	assert.Equal(t, files[102].Path, response.Available.Files[0].Path)
	assert.Equal(t, 103, response.Available.Count)
	assert.Equal(t, "103.00 KB", response.Available.Size)
	assert.Equal(t, 3, response.Available.Pages)
	assert.Equal(t, path+"/102/AO2D.root", files[0].Path, "the search changed the cached order")

	route := "drafts/" + response.Draft
	values := url.Values{"availablePage": {"99"}}
	request("GET", route, values, other.ID, http.StatusNotFound)
	assert.JSONEq(t, `{"drafts":[],"page":1,"hasNext":false}`, string(request("GET", "drafts", nil, other.ID, http.StatusOK)))
	var listing struct {
		Drafts []struct {
			ID       string
			EditedAt time.Time
		}
	}
	require.NoError(t, json.Unmarshal(request("GET", "drafts", nil, user.ID, http.StatusOK), &listing))
	require.Len(t, listing.Drafts, 1)
	assert.Equal(t, response.Draft, listing.Drafts[0].ID)
	assert.False(t, listing.Drafts[0].EditedAt.IsZero())
	require.NoError(t, json.Unmarshal(request("GET", route, values, user.ID, http.StatusOK), &response))
	require.Len(t, response.Available.Files, 3)
	assert.Equal(t, 3, response.Available.Number)
	assert.Equal(t, path+"/100/AO2D.root", response.Available.Files[0].Path)

	values.Set("action", "select")
	values.Set("file", "/outside/AO2D.root")
	request("PATCH", route+"/selection", values, user.ID, http.StatusUnprocessableEntity)
	values.Set("file", path+"/100/AO2D.root")
	require.NoError(t, json.Unmarshal(request("PATCH", route+"/selection", values, user.ID, http.StatusOK), &response))
	require.Len(t, response.Available.Files, 2)
	assert.Equal(t, 102, response.Available.Count)
	assert.Equal(t, "102.00 KB", response.Available.Size)
	assert.Equal(t, []jalien.AODFile{files[2]}, response.Selected.Files)
	assert.Equal(t, "1.00 KB", response.Selected.Size)

	values.Set("action", "remove")
	require.NoError(t, json.Unmarshal(request("PATCH", route+"/selection", values, user.ID, http.StatusOK), &response))
	assert.Equal(t, 103, response.Available.Count)
	assert.Empty(t, response.Selected.Files)
	ut.JAliEn.AssertExpectations(t)
}

func TestTrainingDatasetHandler_FindAods_JAlienError(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("FindAODFiles", path).Return(nil, errors.New("cannot execute find command"))

	req, err := http.NewRequest("POST", fmt.Sprintf("/training-datasets/drafts?initial=search&path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, `"JAlien" external service is unreachable`)
}

func TestTrainingDatasetHandler_FindAods_JAlienUnreachable(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	assert.NoError(t, ut.User.Create(user))

	path := "/some/path"
	ut.JAliEn.On("FindAODFiles", path).Return(nil, NewMockTimeoutError())

	req, err := http.NewRequest("POST", fmt.Sprintf("/training-datasets/drafts?initial=search&path=%s", path), nil)
	assert.NoError(t, err)
	HTMXReq(req)
	rr := addSessionCookie(t, ut.Auth, req, user.ID)

	ut.Router.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	responseBody := rr.Body.String()
	assert.Contains(t, responseBody, `"JAlien" external service is unreachable`)
}

func TestTrainingDatasetHandler_Index_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-datasets", nil)
}

func TestTrainingDatasetHandler_List_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-datasets/list", nil)
}

func TestTrainingDatasetHandler_Show_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-datasets/1", nil)
}

func TestTrainingDatasetHandler_New_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-datasets/new", nil)
}

func TestTrainingDatasetHandler_Create_Unauthorized(t *testing.T) {
	trainingDataset := models.TrainingDataset{
		Name: "New Machine",
		AODFiles: []jalien.AODFile{{
			Name:      "AO2D.root",
			Path:      "/alice/sim/2024/LHC24b1b/0/567454/AOD/002/AO2D.root",
			Size:      2312421213,
			LHCPeriod: "LHC24b1b",
			RunNumber: 567454,
			AODNumber: 2,
		}},
		UserId: 1, // Arbitrary user ID
	}
	body, err := json.Marshal(trainingDataset)
	assert.NoError(t, err)

	testUnauthorized(t, "POST", "/training-datasets", body)
}

func TestTrainingDatasetHandler_Delete_Unauthorized(t *testing.T) {
	testUnauthorized(t, "DELETE", "/training-datasets/1", nil)
}

func TestTrainingDatasetHandler_ExploreDirectory_Unauthorized(t *testing.T) {
	testUnauthorized(t, "GET", "/training-datasets/explore-directory", nil)
}

func TestTrainingDatasetHandler_FindAods_Unauthorized(t *testing.T) {
	testUnauthorized(t, "POST", "/training-datasets/drafts", nil)
}

func TestTrainingDatasetHandler_ListSortsNamesWithoutCase(t *testing.T) {
	ut, cleanup := setupIntegrationTest(t)
	defer cleanup()

	user := &models.User{CernPersonId: "12345", Username: "user1"}
	require.NoError(t, ut.User.Create(user))
	for _, name := range []string{"beta", "Alpha", "Gamma"} {
		require.NoError(t, ut.TrainingDataset.Create(&models.TrainingDataset{Name: name, UserId: user.ID}))
	}
	for sort, names := range map[string][]string{
		"name-asc": {"Alpha", "beta", "Gamma"}, "name-desc": {"Gamma", "beta", "Alpha"},
	} {
		req, err := http.NewRequest("GET", "/training-datasets/list?sort="+sort, nil)
		require.NoError(t, err)
		HTMXReq(req)
		rr := addSessionCookie(t, ut.Auth, req, user.ID)
		ut.Router.ServeHTTP(rr, req)
		require.Equal(t, http.StatusOK, rr.Code)
		previous := -1
		for _, name := range names {
			index := strings.Index(rr.Body.String(), ">"+name+"</a>")
			require.Greater(t, index, previous, sort+" "+name)
			previous = index
		}
	}
}
