package feedbackItem

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt/servers/assessment/assessmentType"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
	"github.com/prompt-edu/prompt/servers/assessment/evaluations/feedbackItem/feedbackItemDTO"
)

var ErrFeedbackItemNotFound = errors.New("feedback item not found")
var ErrNotFeedbackItemAuthor = errors.New("you are not the author of this feedback item")

type evaluationCompletionProvider interface {
	CheckEvaluationIsEditable(ctx context.Context, qtx *db.Queries, authHeader string, courseParticipationID, coursePhaseID, authorCourseParticipationID uuid.UUID, evaluationType assessmentType.AssessmentType) error
}

type FeedbackItemService struct {
	queries              db.Queries
	conn                 *pgxpool.Pool
	evaluationCompletion evaluationCompletionProvider
}

func NewFeedbackItemService(queries db.Queries, conn *pgxpool.Pool, evaluationCompletion evaluationCompletionProvider) *FeedbackItemService {
	return &FeedbackItemService{
		queries:              queries,
		conn:                 conn,
		evaluationCompletion: evaluationCompletion,
	}
}

func (s *FeedbackItemService) GetFeedbackItem(ctx context.Context, feedbackItemID uuid.UUID) (feedbackItemDTO.FeedbackItem, error) {
	feedbackItem, err := s.queries.GetFeedbackItem(ctx, feedbackItemID)
	if err != nil {
		return feedbackItemDTO.FeedbackItem{}, fmt.Errorf("could not get feedback item: %w", err)
	}
	return feedbackItemDTO.MapDBFeedbackItemToFeedbackItemDTO(feedbackItem), nil
}

func (s *FeedbackItemService) ListFeedbackItemsForCoursePhase(ctx context.Context, coursePhaseID uuid.UUID) ([]feedbackItemDTO.FeedbackItem, error) {
	feedbackItems, err := s.queries.ListFeedbackItemsForCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not list feedback items for course phase: %w", err)
	}
	return feedbackItemDTO.GetFeedbackItemDTOsFromDBModels(feedbackItems), nil
}

func (s *FeedbackItemService) ListFeedbackItemsForParticipantInPhase(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) ([]feedbackItemDTO.FeedbackItem, error) {
	feedbackItems, err := s.queries.ListFeedbackItemsForParticipantInPhase(ctx, db.ListFeedbackItemsForParticipantInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return nil, fmt.Errorf("could not list feedback items for participant in phase: %w", err)
	}
	return feedbackItemDTO.GetFeedbackItemDTOsFromDBModels(feedbackItems), nil
}

func (s *FeedbackItemService) ListFeedbackItemsForTutorInPhase(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) ([]feedbackItemDTO.FeedbackItem, error) {
	feedbackItems, err := s.queries.ListFeedbackItemsForTutorInPhase(ctx, db.ListFeedbackItemsForTutorInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return nil, fmt.Errorf("could not list feedback items for tutor in phase: %w", err)
	}
	return feedbackItemDTO.GetFeedbackItemDTOsFromDBModels(feedbackItems), nil
}

func (s *FeedbackItemService) ListFeedbackItemsByAuthorInPhase(ctx context.Context, authorCourseParticipationID, coursePhaseID uuid.UUID) ([]feedbackItemDTO.FeedbackItem, error) {
	feedbackItems, err := s.queries.ListFeedbackItemsByAuthorInPhase(ctx, db.ListFeedbackItemsByAuthorInPhaseParams{
		AuthorCourseParticipationID: authorCourseParticipationID,
		CoursePhaseID:               coursePhaseID,
	})
	if err != nil {
		return nil, fmt.Errorf("could not list feedback items by author in phase: %w", err)
	}
	return feedbackItemDTO.GetFeedbackItemDTOsFromDBModels(feedbackItems), nil
}

func (s *FeedbackItemService) CreateFeedbackItem(ctx context.Context, authHeader string, req feedbackItemDTO.CreateFeedbackItemRequest) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not begin feedback item creation transaction: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	err = s.evaluationCompletion.CheckEvaluationIsEditable(ctx, qtx, authHeader, req.CourseParticipationID, req.CoursePhaseID, req.AuthorCourseParticipationID, req.Type)
	if err != nil {
		return err
	}

	err = qtx.CreateFeedbackItem(ctx, db.CreateFeedbackItemParams{
		ID:                          uuid.New(),
		FeedbackType:                req.FeedbackType,
		FeedbackText:                req.FeedbackText,
		CourseParticipationID:       req.CourseParticipationID,
		CoursePhaseID:               req.CoursePhaseID,
		AuthorCourseParticipationID: req.AuthorCourseParticipationID,
		Type:                        assessmentType.MapDTOtoDBAssessmentType(req.Type),
	})
	if err != nil {
		return fmt.Errorf("could not create feedback item: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *FeedbackItemService) UpdateFeedbackItem(ctx context.Context, authHeader string, feedbackItemID, coursePhaseID, authorCourseParticipationID uuid.UUID, req feedbackItemDTO.UpdateFeedbackItemRequest) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not begin feedback item update transaction: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetFeedbackItem(ctx, feedbackItemID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrFeedbackItemNotFound
		}
		return fmt.Errorf("could not get feedback item: %w", err)
	}

	if existing.CoursePhaseID != coursePhaseID {
		return ErrFeedbackItemNotFound
	}
	if existing.AuthorCourseParticipationID != authorCourseParticipationID {
		return ErrNotFeedbackItemAuthor
	}

	err = s.evaluationCompletion.CheckEvaluationIsEditable(ctx, qtx, authHeader, existing.CourseParticipationID, existing.CoursePhaseID, existing.AuthorCourseParticipationID, assessmentType.MapDBAssessmentTypeToDTO(existing.Type))
	if err != nil {
		return err
	}

	rows, err := qtx.UpdateFeedbackItem(ctx, db.UpdateFeedbackItemParams{
		ID:                          feedbackItemID,
		CoursePhaseID:               coursePhaseID,
		AuthorCourseParticipationID: authorCourseParticipationID,
		FeedbackType:                req.FeedbackType,
		FeedbackText:                req.FeedbackText,
	})
	if err != nil {
		return fmt.Errorf("could not update feedback item: %w", err)
	}
	if rows == 0 {
		return ErrFeedbackItemNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

func (s *FeedbackItemService) DeleteFeedbackItem(ctx context.Context, authHeader string, feedbackItemID, coursePhaseID, authorCourseParticipationID uuid.UUID) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not begin feedback item deletion transaction: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetFeedbackItem(ctx, feedbackItemID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrFeedbackItemNotFound
		}
		return fmt.Errorf("could not get feedback item: %w", err)
	}

	if existing.CoursePhaseID != coursePhaseID {
		return ErrFeedbackItemNotFound
	}
	if existing.AuthorCourseParticipationID != authorCourseParticipationID {
		return ErrNotFeedbackItemAuthor
	}

	err = s.evaluationCompletion.CheckEvaluationIsEditable(ctx, qtx, authHeader, existing.CourseParticipationID, existing.CoursePhaseID, existing.AuthorCourseParticipationID, assessmentType.MapDBAssessmentTypeToDTO(existing.Type))
	if err != nil {
		return err
	}

	rows, err := qtx.DeleteFeedbackItem(ctx, db.DeleteFeedbackItemParams{
		ID:                          feedbackItemID,
		CoursePhaseID:               coursePhaseID,
		AuthorCourseParticipationID: authorCourseParticipationID,
	})
	if err != nil {
		return fmt.Errorf("could not delete feedback item: %w", err)
	}
	if rows == 0 {
		return ErrFeedbackItemNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}
