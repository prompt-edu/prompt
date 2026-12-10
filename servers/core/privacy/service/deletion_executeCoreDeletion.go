package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	log "github.com/sirupsen/logrus"
)

// ExecuteCoreDeletion deletes the subject's core data and files. pendingFileIDs are files an
// earlier run failed to delete, deleted along with the ones still found through the subject.
// It returns the files that are still not deleted, so a retry can find them again.
func (s *PrivacyService) ExecuteCoreDeletion(ctx context.Context, subject sdk.SubjectIdentifiers, pendingFileIDs []uuid.UUID) ([]uuid.UUID, error) {

	// collect application file IDs
	// must happen before the student delete
	fileIDs, err := s.collectApplicationFileIDs(ctx, subject.CourseParticipationIDs)
	if err != nil {
		return pendingFileIDs, fmt.Errorf("collect application file IDs: %w", err)
	}

	// profile pictures are matched through the student record, so collect them before it is deleted
	profilePictureFileIDs, err := s.collectProfilePictureFileIDs(ctx, subject)
	if err != nil {
		return pendingFileIDs, fmt.Errorf("collect profile picture file IDs: %w", err)
	}

	// begin transaction
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return pendingFileIDs, fmt.Errorf("begin deletion transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.queries.WithTx(tx)

	// Student record related
	if err := deleteStudentScopedData(ctx, q, subject.StudentID); err != nil {
		return pendingFileIDs, fmt.Errorf("delete student-scoped data: %w", err)
	}

	// user / keycloak record related
	if err := deleteUserScopedData(ctx, q, subject.UserID); err != nil {
		return pendingFileIDs, fmt.Errorf("delete user-scoped data: %w", err)
	}

	// commit transaction
	if err := tx.Commit(ctx); err != nil {
		return pendingFileIDs, fmt.Errorf("commit deletion transaction: %w", err)
	}

	// The student record is already gone, so every file cleanup runs even when another fails,
	// and the failed ones are returned: a retry could no longer find them through the student.
	// Deleting a picture's file cascades to its profile_picture row.
	remainingFileIDs, err := s.deleteFiles(ctx, fileIDs, profilePictureFileIDs, pendingFileIDs)
	if err != nil {
		return remainingFileIDs, err
	}

	// Privacy Exports
	if err := s.archiveSubjectPrivacyExports(ctx, subject.UserID); err != nil {
		return nil, fmt.Errorf("archive privacy exports: %w", err)
	}

	return nil, nil
}

func (s *PrivacyService) collectApplicationFileIDs(ctx context.Context, courseParticipationIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(courseParticipationIDs) == 0 {
		return nil, nil
	}
	return s.queries.GetApplicationFileIDsByCourseParticipationIDs(ctx, courseParticipationIDs)
}

func deleteStudentScopedData(ctx context.Context, q *db.Queries, studentID uuid.UUID) error {

	if studentID == uuid.Nil {
		return nil
	}

	// related records delete with cascade
	if err := q.DeleteStudentByID(ctx, studentID); err != nil {
		return fmt.Errorf("delete student row: %w", err)
	}
	return nil
}

func deleteUserScopedData(ctx context.Context, q *db.Queries, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return nil
	}

	if err := q.AnonymizeNotesByAuthor(ctx, userID); err != nil {
		return fmt.Errorf("anonymize authored notes: %w", err)
	}

	if err := q.AnonymizeFilesByUploader(ctx, userID.String()); err != nil {
		return fmt.Errorf("anonymize uploaded files: %w", err)
	}

	if err := q.ScrubDeletionRequestAuditorByID(ctx, pgtype.UUID{Bytes: userID, Valid: true}); err != nil {
		return fmt.Errorf("scrub auditor identity: %w", err)
	}
	return nil
}

// deleteFiles deletes each given file once and returns the ones it could not delete. A file
// that no longer exists counts as deleted.
func (s *PrivacyService) deleteFiles(ctx context.Context, fileIDGroups ...[]uuid.UUID) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	var failed []uuid.UUID
	var errs []error
	for _, fileIDs := range fileIDGroups {
		for _, fileID := range fileIDs {
			if seen[fileID] {
				continue
			}
			seen[fileID] = true

			err := s.applicationFiles.DeleteFile(ctx, fileID, true)
			if err == nil || errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			log.WithError(err).WithField("fileID", fileID).Warn("failed to delete file during privacy deletion")
			failed = append(failed, fileID)
			errs = append(errs, fmt.Errorf("file %s: %w", fileID, err))
		}
	}
	if len(errs) > 0 {
		return failed, fmt.Errorf("failed to delete %d of %d files: %w", len(errs), len(seen), errors.Join(errs...))
	}
	return nil, nil
}

func (s *PrivacyService) archiveSubjectPrivacyExports(ctx context.Context, userID uuid.UUID) error {
	if userID == uuid.Nil {
		return nil
	}

	exportIDs, err := s.queries.GetExportIDsForUser(ctx, pgtype.UUID{Bytes: userID, Valid: true})
	if err != nil {
		return fmt.Errorf("list exports: %w", err)
	}
	for _, exportID := range exportIDs {
		if err := s.ArchiveExport(ctx, exportID); err != nil {
			return fmt.Errorf("archive export %s: %w", exportID, err)
		}
	}
	return nil
}
