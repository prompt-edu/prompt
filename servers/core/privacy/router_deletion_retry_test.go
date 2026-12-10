package privacy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	sdkTypes "github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/privacy/privacyDTO"
	"github.com/prompt-edu/prompt/servers/core/standaloneModule"
	"github.com/prompt-edu/prompt/servers/core/storage"
	"github.com/prompt-edu/prompt/servers/core/storage/privacyexport"
)

type flakyModule struct {
	mu       sync.Mutex
	failing  bool
	received []sdkTypes.PrivacyDeletionRequest
}

func (m *flakyModule) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body sdkTypes.PrivacyDeletionRequest
	_ = json.NewDecoder(r.Body).Decode(&body)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.received = append(m.received, body)
	if m.failing {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (m *flakyModule) recover() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failing = false
}

func (m *flakyModule) requests() []sdkTypes.PrivacyDeletionRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sdkTypes.PrivacyDeletionRequest(nil), m.received...)
}

func (suite *RouterTestSuite) insertStudentWithParticipation() (uuid.UUID, uuid.UUID) {
	studentID, courseID, participationID := uuid.New(), uuid.New(), uuid.New()
	_, err := suite.testDB.Conn.Exec(suite.ctx, `
		WITH s AS (
			INSERT INTO student (id, first_name, last_name, email, matriculation_number, university_login, has_university_account, gender)
			VALUES ($1, 'Rita', 'Retry', $4, '', '', false, 'female')
		), c AS (
			INSERT INTO course (id, name, start_date, end_date, semester_tag, course_type, ects)
			VALUES ($2, $5, '2024-10-01', '2025-01-01', 'ios2425', 'practical course', 10)
		)
		INSERT INTO course_participation (id, course_id, student_id) VALUES ($3, $2, $1)`,
		studentID, courseID, participationID, studentID.String()+"@example.com", "Retry course "+courseID.String())
	suite.Require().NoError(err)
	return studentID, participationID
}

func (suite *RouterTestSuite) insertDeletionRequest(studentID uuid.UUID) privacyDTO.PrivacyDeletionRequest {
	row, err := suite.testDB.Queries.CreateAdminInitiatedDeletionRequest(suite.ctx, db.CreateAdminInitiatedDeletionRequestParams{
		ID:        uuid.New(),
		StudentID: pgtype.UUID{Bytes: studentID, Valid: true},
		AuditorID: pgtype.UUID{Bytes: uuid.New(), Valid: true},
	})
	suite.Require().NoError(err)
	return privacyDTO.GetPrivacyDeletionRequestDTOFromDBModel(row)
}

func (suite *RouterTestSuite) deletionRequest(id uuid.UUID) db.PrivacyDeletionRequest {
	record, err := suite.testDB.Queries.GetDeletionRequestByID(suite.ctx, id)
	suite.Require().NoError(err)
	return record
}

func (suite *RouterTestSuite) subrequestsBySource(requestID uuid.UUID) map[string]db.PrivacyDeletionSubrequest {
	rows, err := suite.testDB.Conn.Query(suite.ctx, `
		SELECT source_name, status, completed_at FROM privacy_deletion_subrequest WHERE deletion_request_id = $1`, requestID)
	suite.Require().NoError(err)
	defer rows.Close()

	bySource := map[string]db.PrivacyDeletionSubrequest{}
	for rows.Next() {
		var sub db.PrivacyDeletionSubrequest
		suite.Require().NoError(rows.Scan(&sub.SourceName, &sub.Status, &sub.CompletedAt))
		bySource[sub.SourceName] = sub
	}
	suite.Require().NoError(rows.Err())
	return bySource
}

func postRetry(router *gin.Engine, requestID string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/privacy/admin/data-deletions/"+requestID+"/retry", nil)
	router.ServeHTTP(w, req)
	return w
}

// listedAsRetryable reports the retryable flag the admin list shows for a request.
func (suite *RouterTestSuite) listedAsRetryable(router *gin.Engine, requestID uuid.UUID) bool {
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/privacy/admin/data-deletions", nil)
	router.ServeHTTP(w, req)
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())

	var listed []privacyDTO.AdminPrivacyDeletionRequest
	suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &listed))
	for _, request := range listed {
		if request.ID == requestID {
			return request.Retryable
		}
	}
	suite.FailNow("deletion request missing from the admin list", requestID.String())
	return false
}

func (suite *RouterTestSuite) TestRetryReachesTheFailedModuleAfterCoreDeletedTheStudent() {
	module := &flakyModule{failing: true}
	server := httptest.NewServer(module)
	defer server.Close()
	privacyService := newPrivacyService(suite.testDB, privacyexport.NewExportStorage(&storage.MockStorageAdapter{}),
		standaloneModule.Module{Name: "Flaky", BaseURL: server.URL})
	router := setupRouter(privacyService)

	studentID, participationID := suite.insertStudentWithParticipation()
	record := suite.insertDeletionRequest(studentID)

	state, err := privacyService.PrepareDataDeletion(suite.ctx, record)
	suite.Require().NoError(err)
	privacyService.RunDataDeletion(suite.ctx, "", state)

	suite.Equal(db.PrivacyDeletionRequestStatusFailed, suite.deletionRequest(record.ID).Status)
	_, err = suite.testDB.Queries.GetStudent(suite.ctx, studentID)
	suite.Error(err, "core deletes the student even though the module failed")
	coreDoneAt := suite.subrequestsBySource(record.ID)["Core"].CompletedAt
	suite.True(suite.listedAsRetryable(router, record.ID), "a failed request with stored identifiers is retryable")

	module.recover()
	w := postRetry(router, record.ID.String())
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())

	suite.Eventually(func() bool {
		return suite.deletionRequest(record.ID).Status == db.PrivacyDeletionRequestStatusSucceeded
	}, 10*time.Second, 50*time.Millisecond)

	requests := module.requests()
	suite.Require().Len(requests, 2)
	retried := requests[1].SubjectIdentifiers
	suite.Equal(studentID, retried.StudentID)
	suite.Equal([]uuid.UUID{participationID}, retried.CourseParticipationIDs)

	subrequests := suite.subrequestsBySource(record.ID)
	suite.Equal(db.PrivacyDeletionSubrequestStatusSucceeded, subrequests["Flaky"].Status)
	suite.Equal(coreDoneAt, subrequests["Core"].CompletedAt, "the succeeded core deletion is not run again")
	suite.Nil(suite.deletionRequest(record.ID).SubjectIdentifiers, "the identifiers are dropped once the request succeeded")
	suite.False(suite.listedAsRetryable(router, record.ID), "a succeeded request is not retryable")

	suite.Equal(http.StatusConflict, postRetry(router, record.ID.String()).Code, "a succeeded request cannot be retried")
}

func (suite *RouterTestSuite) TestRetryRerunsSubrequestsWhoseOutcomeWasNeverRecorded() {
	module := &flakyModule{failing: true}
	server := httptest.NewServer(module)
	defer server.Close()
	privacyService := newPrivacyService(suite.testDB, privacyexport.NewExportStorage(&storage.MockStorageAdapter{}),
		standaloneModule.Module{Name: "Flaky", BaseURL: server.URL})
	router := setupRouter(privacyService)

	studentID, _ := suite.insertStudentWithParticipation()
	record := suite.insertDeletionRequest(studentID)

	state, err := privacyService.PrepareDataDeletion(suite.ctx, record)
	suite.Require().NoError(err)
	privacyService.RunDataDeletion(suite.ctx, "", state)
	suite.Require().Equal(db.PrivacyDeletionRequestStatusFailed, suite.deletionRequest(record.ID).Status)

	// The module call failed, but writing that outcome failed too, so the subrequest is
	// still pending while the request as a whole is failed.
	_, err = suite.testDB.Conn.Exec(suite.ctx, `
		UPDATE privacy_deletion_subrequest SET status = 'pending', completed_at = NULL, error_message = ''
		WHERE deletion_request_id = $1 AND source_name = 'Flaky'`, record.ID)
	suite.Require().NoError(err)

	module.recover()
	w := postRetry(router, record.ID.String())
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())

	suite.Eventually(func() bool {
		return suite.deletionRequest(record.ID).Status == db.PrivacyDeletionRequestStatusSucceeded
	}, 10*time.Second, 50*time.Millisecond)
	suite.Len(module.requests(), 2, "the module is asked again")
	suite.Equal(db.PrivacyDeletionSubrequestStatusSucceeded, suite.subrequestsBySource(record.ID)["Flaky"].Status)
}

func (suite *RouterTestSuite) TestRetryDeletesTheFilesWhoseCleanupFailed() {
	var blobDeletionFails atomic.Bool
	blobDeletionFails.Store(true)
	fileStorage := &storage.MockStorageAdapter{DeleteFunc: func(context.Context, string) error {
		if blobDeletionFails.Load() {
			return errors.New("storage unavailable")
		}
		return nil
	}}
	privacyService := newPrivacyServiceWithFileStorage(suite.testDB, privacyexport.NewExportStorage(&storage.MockStorageAdapter{}), fileStorage)
	router := setupRouter(privacyService)

	// The picture is only found through the student's university login, as for an
	// admin-initiated request that knows no account.
	studentID, fileID, userID := uuid.New(), uuid.New(), uuid.New()
	login := studentID.String()[:8]
	_, err := suite.testDB.Conn.Exec(suite.ctx, `
		WITH s AS (
			INSERT INTO student (id, first_name, last_name, email, matriculation_number, university_login, has_university_account, gender)
			VALUES ($1, 'Pia', 'Picture', $4, '', $3, true, 'female')
		), f AS (
			INSERT INTO files (id, filename, original_filename, content_type, size_bytes, storage_key, uploaded_by_user_id)
			VALUES ($2, 'pia.jpg', 'profile-picture.jpg', 'image/jpeg', 2048, $6, $7)
		)
		INSERT INTO profile_picture (user_id, university_login, file_id) VALUES ($5, $3, $2)`,
		studentID, fileID, login, studentID.String()+"@example.com", userID,
		"profile-picture/"+fileID.String()+".jpg", userID.String())
	suite.Require().NoError(err)
	record := suite.insertDeletionRequest(studentID)

	state, err := privacyService.PrepareDataDeletion(suite.ctx, record)
	suite.Require().NoError(err)
	privacyService.RunDataDeletion(suite.ctx, "", state)

	suite.Equal(db.PrivacyDeletionRequestStatusFailed, suite.deletionRequest(record.ID).Status)
	_, err = suite.testDB.Queries.GetStudent(suite.ctx, studentID)
	suite.Error(err, "the student is deleted before the files are")
	_, err = suite.testDB.Queries.GetFileByID(suite.ctx, fileID)
	suite.NoError(err, "the file whose blob deletion failed keeps its record")
	suite.Equal([]uuid.UUID{fileID}, suite.corePendingFileIDs(record.ID))

	blobDeletionFails.Store(false)
	w := postRetry(router, record.ID.String())
	suite.Require().Equal(http.StatusOK, w.Code, w.Body.String())

	suite.Eventually(func() bool {
		return suite.deletionRequest(record.ID).Status == db.PrivacyDeletionRequestStatusSucceeded
	}, 10*time.Second, 50*time.Millisecond)
	_, err = suite.testDB.Queries.GetFileByID(suite.ctx, fileID)
	suite.ErrorIs(err, pgx.ErrNoRows, "the retry deletes the stored file")
	suite.Empty(suite.corePendingFileIDs(record.ID))
}

func (suite *RouterTestSuite) corePendingFileIDs(requestID uuid.UUID) []uuid.UUID {
	var fileIDs []uuid.UUID
	err := suite.testDB.Conn.QueryRow(suite.ctx, `
		SELECT pending_file_ids FROM privacy_deletion_subrequest
		WHERE deletion_request_id = $1 AND source_name = 'Core'`, requestID).Scan(&fileIDs)
	suite.Require().NoError(err)
	return fileIDs
}

func (suite *RouterTestSuite) TestRetryNeverSendsASecondConfirmationMail() {
	studentID, _ := suite.insertStudentWithParticipation()
	record := suite.insertDeletionRequest(studentID)

	// A failed request whose recipient email was kept, as when clearing it after the
	// first confirmation mail did not succeed.
	_, err := suite.testDB.Conn.Exec(suite.ctx, `
		UPDATE privacy_deletion_request
		SET status = 'failed', completed_at = now(), recipient_email = 'requester@example.com', subject_identifiers = '{}'
		WHERE id = $1`, record.ID)
	suite.Require().NoError(err)

	state, err := suite.privacyService.PrepareDeletionRetry(suite.ctx, record.ID)
	suite.Require().NoError(err)
	suite.Empty(state.Record.RecipientEmail, "the retry run has no one to mail")
}

func (suite *RouterTestSuite) TestRetryRejectsRequestsThatCannotBeRetried() {
	inProgress := suite.insertDeletionRequest(daveStudentID)
	suite.Equal(http.StatusConflict, postRetry(suite.router, inProgress.ID.String()).Code)

	_, err := suite.testDB.Queries.SetDeletionRequestStatus(suite.ctx, db.SetDeletionRequestStatusParams{
		ID:     inProgress.ID,
		Status: db.PrivacyDeletionRequestStatusFailed,
	})
	suite.Require().NoError(err)
	suite.Equal(http.StatusConflict, postRetry(suite.router, inProgress.ID.String()).Code,
		"a request that failed without stored subject identifiers cannot be retried")
	suite.False(suite.listedAsRetryable(suite.router, inProgress.ID),
		"the admin list hides the retry of a request without stored subject identifiers")

	suite.Equal(http.StatusConflict, postRetry(suite.router, uuid.New().String()).Code)
	suite.Equal(http.StatusBadRequest, postRetry(suite.router, "not-a-uuid").Code)
}
