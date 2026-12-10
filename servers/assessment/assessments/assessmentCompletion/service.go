package assessmentCompletion

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/assessmentCompletion/assessmentCompletionDTO"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig/coursePhaseConfigDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/utils"
	log "github.com/sirupsen/logrus"
)

type coursePhaseConfigProvider interface {
	GetCoursePhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (coursePhaseConfigDTO.CoursePhaseConfig, error)
	IsAssessmentDeadlinePassed(ctx context.Context, coursePhaseID uuid.UUID) (bool, error)
}

type AssessmentCompletionService struct {
	queries           db.Queries
	conn              *pgxpool.Pool
	coursePhaseConfig coursePhaseConfigProvider
	checkParticipant  coursePhaseConfig.ParticipantChecker
}

func NewAssessmentCompletionService(queries db.Queries, conn *pgxpool.Pool, coursePhaseConfig coursePhaseConfigProvider, checkParticipant coursePhaseConfig.ParticipantChecker) *AssessmentCompletionService {
	return &AssessmentCompletionService{
		queries:           queries,
		conn:              conn,
		coursePhaseConfig: coursePhaseConfig,
		checkParticipant:  checkParticipant,
	}
}

var ErrAssessmentCompleted = errors.New("assessment already completed")
var ErrResultsReleased = errors.New("action items cannot be changed after the results were released")
var ErrRemainingAssessments = errors.New("cannot mark assessment as completed, remaining assessments exist")
var ErrNoAssessmentCompletion = errors.New("no assessment completion exists to mark as completed")

const (
	minGradeSuggestion = 1.0
	maxGradeSuggestion = 5.0
)

var ErrInvalidGradeSuggestion = fmt.Errorf("grade suggestion must be between %.1f and %.1f", minGradeSuggestion, maxGradeSuggestion)

func (s *AssessmentCompletionService) CheckAssessmentCompletionExists(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (bool, error) {
	exists, err := s.queries.CheckAssessmentCompletionExists(ctx, db.CheckAssessmentCompletionExistsParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not check assessment completion existence: ", err)
		return false, errors.New("could not check assessment completion existence")
	}
	return exists, nil
}

// CheckActionItemsAreEditable is CheckAssessmentIsEditable for action items, which stay editable
// after the assessment is completed until the results are released: the reviewer writes them once
// the decision is made, also with the AI suggestions that only exist from then on.
func (s *AssessmentCompletionService) CheckActionItemsAreEditable(ctx context.Context, qtx *db.Queries, courseParticipationID, coursePhaseID uuid.UUID) error {
	err := s.CheckAssessmentIsEditable(ctx, qtx, courseParticipationID, coursePhaseID)
	if !errors.Is(err, ErrAssessmentCompleted) {
		return err
	}
	released, err := qtx.AreResultsReleased(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if results are released: ", err)
		return errors.New("could not check if results are released")
	}
	if released {
		return ErrResultsReleased
	}
	return nil
}

func (s *AssessmentCompletionService) CheckAssessmentIsEditable(ctx context.Context, qtx *db.Queries, courseParticipationID, coursePhaseID uuid.UUID) error {
	open, err := qtx.IsAssessmentOpen(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if assessment is open: ", err)
		return errors.New("could not check if assessment is open")
	}
	if !open {
		return coursePhaseConfig.ErrNotStarted
	}

	exists, err := qtx.CheckAssessmentCompletionExists(ctx, db.CheckAssessmentCompletionExistsParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not check assessment completion existence: ", err)
		return errors.New("could not check assessment completion existence")
	}
	if exists {
		completion, err := qtx.GetAssessmentCompletion(ctx, db.GetAssessmentCompletionParams{
			CourseParticipationID: courseParticipationID,
			CoursePhaseID:         coursePhaseID,
		})
		if err != nil {
			log.Error("could not get assessment completion: ", err)
			return errors.New("could not get assessment completion")
		}

		if completion.Completed {
			return ErrAssessmentCompleted
		}
	}
	return nil
}

func (s *AssessmentCompletionService) CountRemainingAssessmentsForStudent(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (db.CountRemainingAssessmentsForStudentRow, error) {
	remainingAssessments, err := s.queries.CountRemainingAssessmentsForStudent(ctx, db.CountRemainingAssessmentsForStudentParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not count remaining assessments: ", err)
		return db.CountRemainingAssessmentsForStudentRow{}, errors.New("could not count remaining assessments")
	}
	return remainingAssessments, nil
}

func (s *AssessmentCompletionService) GetAllGrades(ctx context.Context, coursePhaseID uuid.UUID) ([]assessmentCompletionDTO.GradeWithParticipation, error) {
	grades, err := s.queries.GetAllGrades(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get grades by course phase: ", err)
		return nil, errors.New("could not get grades by course phase")
	}

	return assessmentCompletionDTO.GetGradesWithParticipationFromDBGradesWithParticipation(grades), nil
}

func (s *AssessmentCompletionService) GetStudentGrade(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (float64, error) {
	grade, err := s.queries.GetStudentGrade(ctx, db.GetStudentGradeParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		log.Error("could not get student grade: ", err)
		return 0, errors.New("could not get student grade")
	}
	if !grade.Valid {
		return 0, nil
	}
	return utils.MapNumericToFloat64(grade), nil
}

func (s *AssessmentCompletionService) CreateOrUpdateAssessmentCompletion(ctx context.Context, authHeader string, req assessmentCompletionDTO.AssessmentCompletion) error {
	if req.GradeSuggestion < minGradeSuggestion || req.GradeSuggestion > maxGradeSuggestion {
		return ErrInvalidGradeSuggestion
	}

	err := s.checkParticipant(ctx, authHeader, req.CoursePhaseID, req.CourseParticipationID)
	if err != nil {
		return err
	}

	err = s.CheckAssessmentIsEditable(ctx, &s.queries, req.CourseParticipationID, req.CoursePhaseID)
	if err != nil {
		return err
	}

	if req.Completed {
		remaining, err := s.CountRemainingAssessmentsForStudent(ctx, req.CourseParticipationID, req.CoursePhaseID)
		if err != nil {
			return err
		}
		if remaining.RemainingAssessments > 0 {
			return ErrRemainingAssessments
		}
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin assessment completion transaction: ", err)
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = qtx.CreateOrUpdateAssessmentCompletion(ctx, db.CreateOrUpdateAssessmentCompletionParams{
		CourseParticipationID: req.CourseParticipationID,
		CoursePhaseID:         req.CoursePhaseID,
		CompletedAt:           pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Author:                req.Author,
		Comment:               req.Comment,
		GradeSuggestion:       utils.MapFloat64ToNumeric(req.GradeSuggestion),
		Completed:             req.Completed,
	})
	if err != nil {
		log.Error("could not create or update assessment completion: ", err)
		return errors.New("could not create or update assessment completion")
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit assessment completion: ", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *AssessmentCompletionService) MarkAssessmentAsCompleted(ctx context.Context, req assessmentCompletionDTO.AssessmentCompletion) error {
	err := s.CheckAssessmentIsEditable(ctx, &s.queries, req.CourseParticipationID, req.CoursePhaseID)
	if err != nil {
		return err
	}

	exists, err := s.CheckAssessmentCompletionExists(ctx, req.CourseParticipationID, req.CoursePhaseID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNoAssessmentCompletion
	}

	remaining, err := s.CountRemainingAssessmentsForStudent(ctx, req.CourseParticipationID, req.CoursePhaseID)
	if err != nil {
		log.Error("could not count remaining assessments: ", err)
		return errors.New("could not count remaining assessments")
	}
	if remaining.RemainingAssessments > 0 {
		log.Error("cannot mark assessment as completed, remaining assessments exist")
		return ErrRemainingAssessments
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin assessment completion transaction: ", err)
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = qtx.MarkAssessmentAsFinished(ctx, db.MarkAssessmentAsFinishedParams{
		CourseParticipationID: req.CourseParticipationID,
		CoursePhaseID:         req.CoursePhaseID,
		CompletedAt:           pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Author:                req.Author,
	})
	if err != nil {
		log.Error("could not create assessment completion: ", err)
		return errors.New("could not create assessment completion")
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit assessment completion: ", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// MarkAssessmentsAsCompleted marks every eligible assessment in the batch as final and reports the
// others as skipped, so one unfinished assessment does not block the rest of the selection.
func (s *AssessmentCompletionService) MarkAssessmentsAsCompleted(ctx context.Context, coursePhaseID uuid.UUID, courseParticipationIDs []uuid.UUID, author string) (assessmentCompletionDTO.BatchMarkResult, error) {
	result := assessmentCompletionDTO.BatchMarkResult{
		Marked:  []uuid.UUID{},
		Skipped: []assessmentCompletionDTO.SkippedCompletion{},
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin assessment completions transaction: ", err)
		return result, err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	open, err := qtx.IsAssessmentOpen(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not check if assessment is open: ", err)
		return result, errors.New("could not check if assessment is open")
	}
	if !open {
		return result, coursePhaseConfig.ErrNotStarted
	}

	completedAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	for _, courseParticipationID := range uniqueIDs(courseParticipationIDs) {
		reason, err := markCompletedSkipReason(ctx, qtx, courseParticipationID, coursePhaseID)
		if err != nil {
			return result, err
		}
		if reason != "" {
			result.Skipped = append(result.Skipped, assessmentCompletionDTO.SkippedCompletion{
				CourseParticipationID: courseParticipationID,
				Reason:                reason,
			})
			continue
		}

		err = qtx.MarkAssessmentAsFinished(ctx, db.MarkAssessmentAsFinishedParams{
			CourseParticipationID: courseParticipationID,
			CoursePhaseID:         coursePhaseID,
			CompletedAt:           completedAt,
			Author:                author,
		})
		if err != nil {
			log.Error("could not mark assessment as finished: ", err)
			return result, errors.New("could not mark assessment as finished")
		}
		result.Marked = append(result.Marked, courseParticipationID)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit assessment completions: ", err)
		return result, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return result, nil
}

// markCompletedSkipReason returns why an assessment cannot be marked as final, or an empty reason
// when it can.
func markCompletedSkipReason(ctx context.Context, qtx *db.Queries, courseParticipationID, coursePhaseID uuid.UUID) (assessmentCompletionDTO.SkipReason, error) {
	completion, err := qtx.GetAssessmentCompletion(ctx, db.GetAssessmentCompletionParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return assessmentCompletionDTO.SkipReasonNoCompletion, nil
	}
	if err != nil {
		log.Error("could not get assessment completion: ", err)
		return "", errors.New("could not get assessment completion")
	}
	if completion.Completed {
		return assessmentCompletionDTO.SkipReasonAlreadyCompleted, nil
	}

	remaining, err := qtx.CountRemainingAssessmentsForStudent(ctx, db.CountRemainingAssessmentsForStudentParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not count remaining assessments: ", err)
		return "", errors.New("could not count remaining assessments")
	}
	if remaining.RemainingAssessments > 0 {
		return assessmentCompletionDTO.SkipReasonRemainingAssessments, nil
	}

	return "", nil
}

// UnmarkAssessmentsAsCompleted reopens every final assessment in the batch and reports the others
// as skipped.
func (s *AssessmentCompletionService) UnmarkAssessmentsAsCompleted(ctx context.Context, coursePhaseID uuid.UUID, courseParticipationIDs []uuid.UUID) (assessmentCompletionDTO.BatchUnmarkResult, error) {
	result := assessmentCompletionDTO.BatchUnmarkResult{
		Unmarked: []uuid.UUID{},
		Skipped:  []assessmentCompletionDTO.SkippedCompletion{},
	}

	deadlinePassed, err := s.coursePhaseConfig.IsAssessmentDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		return result, err
	}
	if deadlinePassed {
		return result, coursePhaseConfig.ErrDeadlinePassed
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		log.Error("could not begin assessment completions transaction: ", err)
		return result, err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	for _, courseParticipationID := range uniqueIDs(courseParticipationIDs) {
		completion, err := qtx.GetAssessmentCompletion(ctx, db.GetAssessmentCompletionParams{
			CourseParticipationID: courseParticipationID,
			CoursePhaseID:         coursePhaseID,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			log.Error("could not get assessment completion: ", err)
			return result, errors.New("could not get assessment completion")
		}
		if err != nil || !completion.Completed {
			result.Skipped = append(result.Skipped, assessmentCompletionDTO.SkippedCompletion{
				CourseParticipationID: courseParticipationID,
				Reason:                assessmentCompletionDTO.SkipReasonNotCompleted,
			})
			continue
		}

		err = qtx.UnmarkAssessmentAsFinished(ctx, db.UnmarkAssessmentAsFinishedParams{
			CourseParticipationID: courseParticipationID,
			CoursePhaseID:         coursePhaseID,
		})
		if err != nil {
			log.Error("could not unmark assessment as finished: ", err)
			return result, errors.New("could not unmark assessment as finished")
		}
		result.Unmarked = append(result.Unmarked, courseParticipationID)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit assessment completions: ", err)
		return result, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return result, nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}

func (s *AssessmentCompletionService) UnmarkAssessmentAsCompleted(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) error {
	deadlinePassed, err := s.coursePhaseConfig.IsAssessmentDeadlinePassed(ctx, coursePhaseID)
	if err != nil {
		return err
	}
	if deadlinePassed {
		return coursePhaseConfig.ErrDeadlinePassed
	}

	err = s.queries.UnmarkAssessmentAsFinished(ctx, db.UnmarkAssessmentAsFinishedParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not unmark assessment as finished: ", err)
		return errors.New("could not unmark assessment as finished")
	}
	return nil
}

func (s *AssessmentCompletionService) DeleteAssessmentCompletion(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) error {
	err := s.queries.DeleteAssessmentCompletion(ctx, db.DeleteAssessmentCompletionParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not delete assessment completion: ", err)
		return errors.New("could not delete assessment completion")
	}
	return nil
}

func (s *AssessmentCompletionService) ListAssessmentCompletionsByCoursePhase(ctx context.Context, coursePhaseID uuid.UUID) ([]db.AssessmentCompletion, error) {
	completions, err := s.queries.GetAssessmentCompletionsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get completions by course phase: ", err)
		return nil, errors.New("could not get completions by course phase")
	}
	return completions, nil
}

func (s *AssessmentCompletionService) GetAssessmentCompletion(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (db.AssessmentCompletion, error) {
	completion, err := s.queries.GetAssessmentCompletion(ctx, db.GetAssessmentCompletionParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not get assessment completion: ", err)
		return db.AssessmentCompletion{}, errors.New("could not get assessment completion")
	}
	return completion, nil
}
