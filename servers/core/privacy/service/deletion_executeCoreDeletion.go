package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/tracing"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	log "github.com/sirupsen/logrus"
)

func (s *PrivacyService) ExecuteCoreDeletion(ctx context.Context, subject sdk.SubjectIdentifiers) error {
	ctx, span := tracing.Start(ctx, "delete user data in core")
	defer span.End()

	// collect application file IDs
	// must happen before the student delete
	fileIDs, err := s.collectApplicationFileIDs(ctx, subject.CourseParticipationIDs)
	if err != nil {
		return fmt.Errorf("collect application file IDs: %w", err)
	}

	// profile pictures are matched through the student record, so collect them before it is deleted
	profilePictureFileIDs, err := s.collectProfilePictureFileIDs(ctx, subject)
	if err != nil {
		return fmt.Errorf("collect profile picture file IDs: %w", err)
	}

	// begin transaction
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin deletion transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.queries.WithTx(tx)

	// Student record related
	if err := deleteStudentScopedData(ctx, q, subject.StudentID); err != nil {
		return fmt.Errorf("delete student-scoped data: %w", err)
	}

	// user / keycloak record related
	if err := deleteUserScopedData(ctx, q, subject.UserID); err != nil {
		return fmt.Errorf("delete user-scoped data: %w", err)
	}

	// commit transaction
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit deletion transaction: %w", err)
	}

	// The student record is already gone, so each file cleanup runs even when the other fails;
	// a retry could no longer find these files through the student.
	var cleanupErrs []error
	if err := s.deleteApplicationFiles(ctx, fileIDs); err != nil {
		cleanupErrs = append(cleanupErrs, fmt.Errorf("delete application files: %w", err))
	}
	// deleting a picture's file cascades to its profile_picture row
	if err := s.deleteProfilePictureFiles(ctx, profilePictureFileIDs); err != nil {
		cleanupErrs = append(cleanupErrs, fmt.Errorf("delete profile pictures: %w", err))
	}
	if err := errors.Join(cleanupErrs...); err != nil {
		return err
	}

	// Privacy Exports
	if err := s.archiveSubjectPrivacyExports(ctx, subject.UserID); err != nil {
		return fmt.Errorf("archive privacy exports: %w", err)
	}

	return nil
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

func (s *PrivacyService) deleteApplicationFiles(ctx context.Context, fileIDs []uuid.UUID) error {
	var errs []error
	for _, fileID := range fileIDs {
		if err := s.applicationFiles.DeleteFile(ctx, fileID, true); err != nil {
			log.WithError(err).WithField("fileID", fileID).Warn("failed to delete application file during privacy deletion")
			errs = append(errs, fmt.Errorf("file %s: %w", fileID, err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("failed to delete %d of %d application files: %w", len(errs), len(fileIDs), errors.Join(errs...))
	}
	return nil
}

func (s *PrivacyService) deleteProfilePictureFiles(ctx context.Context, fileIDs []uuid.UUID) error {
	var errs []error
	for _, fileID := range fileIDs {
		if err := s.applicationFiles.DeleteFile(ctx, fileID, true); err != nil {
			log.WithError(err).WithField("fileID", fileID).Warn("failed to delete profile picture during privacy deletion")
			errs = append(errs, fmt.Errorf("file %s: %w", fileID, err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("failed to delete %d of %d profile pictures: %w", len(errs), len(fileIDs), errors.Join(errs...))
	}
	return nil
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
