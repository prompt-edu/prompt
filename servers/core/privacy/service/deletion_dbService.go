package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	authService "github.com/prompt-edu/prompt/servers/core/auth/service"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/privacy/privacyDTO"
	coreutils "github.com/prompt-edu/prompt/servers/core/utils"
)

// CreateDeletionRequest inserts a new deletion request in pending_approval state for the
// caller identified by the request's token. Execution is not started here; it waits for
// an admin to approve. Callers must run ValidateUserMayCreateDeletionRequest first.
func CreateDeletionRequest(c *gin.Context) (privacyDTO.PrivacyDeletionRequest, error) {
	subjectIdentifiers, err := authService.GetSubjectIdentifiers(c)
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, err
	}

	record, err := PrivacyServiceSingleton.queries.CreateNewDeletionRequest(c, db.CreateNewDeletionRequestParams{
		ID:        uuid.New(),
		UserID:    subjectIdentifiers.UserID,
		StudentID: pgtype.UUID{Bytes: subjectIdentifiers.StudentID, Valid: subjectIdentifiers.StudentID != uuid.Nil},
		State:     db.PrivacyDeletionRequestStatePendingApproval,
	})
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to create deletion request: %w", err)
	}
	return privacyDTO.GetPrivacyDeletionRequestDTOFromDBModel(record), nil
}

// GetDeletionRequestWithSubrequests fetches a deletion request by id, including its
// subrequests. Callers must validate ownership separately.
func GetDeletionRequestWithSubrequests(c *gin.Context, requestID uuid.UUID) (privacyDTO.PrivacyDeletionRequest, error) {
	record, err := PrivacyServiceSingleton.queries.GetDeletionRequestByIDWithSubrequests(c, requestID)
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, err
	}
	return privacyDTO.GetPrivacyDeletionRequestWithSubrequestsDTOFromDBModel(record)
}

// GetLatestDeletionRequestForUser returns the calling user's most recent deletion
// request together with its subrequests, or nil if the user has never requested one.
func GetLatestDeletionRequestForUser(c *gin.Context) (*privacyDTO.PrivacyDeletionRequest, error) {
	userID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve user identity: %w", err)
	}

	record, err := PrivacyServiceSingleton.queries.GetLatestDeletionRequestForUserWithSubrequests(c, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to fetch latest deletion request: %w", err)
	}

	dto, err := privacyDTO.GetPrivacyDeletionRequestWithSubrequestsDTOFromDBModel(record)
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

func GetAllDeletionRequests(c context.Context) ([]privacyDTO.AdminPrivacyDeletionRequest, error) {
	dbRecords, err := PrivacyServiceSingleton.queries.GetAllDeletionRequests(c)
	if err != nil {
		return nil, err
	}

	results := make([]privacyDTO.AdminPrivacyDeletionRequest, 0, len(dbRecords))
	for _, dbRec := range dbRecords {
		dto, err := privacyDTO.GetAdminPrivacyDeletionRequestDTOFromDBModel(dbRec)
		if err != nil {
			return nil, err
		}
		results = append(results, dto)
	}
	return results, nil
}

func RejectDeletionRequest(c *gin.Context, requestID uuid.UUID, note string) (privacyDTO.PrivacyDeletionRequest, error) {
	auditorID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to resolve auditor identity: %w", err)
	}

	tx, err := PrivacyServiceSingleton.conn.Begin(c)
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(c) }()
	txQueries := PrivacyServiceSingleton.queries.WithTx(tx)

	if err := txQueries.SetDeletionRequestAuditor(c, db.SetDeletionRequestAuditorParams{
		ID:           requestID,
		AuditorID:    auditorID.String(),
		AuditorName:  coreutils.GetUserNameFromContext(c),
		AuditorEmail: coreutils.GetUserEmailFromContext(c),
		AuditorNote:  note,
	}); err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to set auditor: %w", err)
	}

	record, err := txQueries.SetDeletionRequestState(c, db.SetDeletionRequestStateParams{
		ID:    requestID,
		State: db.PrivacyDeletionRequestStateRejected,
	})
	if err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to set state: %w", err)
	}

	if err := tx.Commit(c); err != nil {
		return privacyDTO.PrivacyDeletionRequest{}, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return privacyDTO.GetPrivacyDeletionRequestDTOFromDBModel(record), nil
}
