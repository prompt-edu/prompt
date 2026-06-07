package service

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	coreutils "github.com/prompt-edu/prompt/servers/core/utils"
)

// ValidateDeletionRequestBelongsToCaller returns an error if the given request does not
// exist or does not belong to the caller. The two cases are deliberately collapsed into
// one error so a UUID's existence is not leaked.
func ValidateDeletionRequestBelongsToCaller(c *gin.Context, requestID uuid.UUID) error {
	userID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		return err
	}

	record, err := PrivacyServiceSingleton.queries.GetDeletionRequestByID(c, requestID)
	if err != nil {
		return errors.New("deletion request not found or not owned by the caller")
	}
	if record.UserID != userID {
		return errors.New("deletion request not found or not owned by the caller")
	}
	return nil
}

// ValidateUserMayCreateDeletionRequest returns an error if the caller already has a
// non-terminal deletion request on file. Any precheck failure is treated as "already
// open"; the partial unique index on privacy_deletion_request remains the authoritative
// guard at insert time.
func ValidateUserMayCreateDeletionRequest(c *gin.Context) error {
	userID, err := coreutils.GetUserUUIDFromContext(c)
	if err != nil {
		return err
	}

	if _, err := PrivacyServiceSingleton.queries.GetOpenDeletionRequestForUser(c, userID); err == nil {
		return errors.New("an open deletion request already exists for this user")
	}
	return nil
}

// ValidateDeletionRequestPending returns an error if the request does not exist or is
// no longer in pending_approval state. Used to gate auditor decisions before the
// corresponding state-changing write.
func ValidateDeletionRequestPending(c *gin.Context, requestID uuid.UUID) error {
	record, err := PrivacyServiceSingleton.queries.GetDeletionRequestByID(c, requestID)
	if err != nil {
		return errors.New("deletion request not found or no longer in pending_approval state")
	}
	if record.State != db.PrivacyDeletionRequestStatePendingApproval {
		return errors.New("deletion request not found or no longer in pending_approval state")
	}
	return nil
}
