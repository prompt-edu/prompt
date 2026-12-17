package coursePhaseDeletion

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/interview/db/sqlc"
)

// implemnts promptTypes' CoursePhaseDeletionHandler interface

type CoursePhaseDeletionService struct {
	queries db.Queries
	conn    *pgxpool.Pool
}

func NewCoursePhaseDeletionService(queries db.Queries, conn *pgxpool.Pool) *CoursePhaseDeletionService {
	return &CoursePhaseDeletionService{
		queries: queries,
		conn:    conn,
	}
}

func (s *CoursePhaseDeletionService) HandleCoursePhaseDeletion(c *gin.Context, coursePhaseID uuid.UUID) error {
	ctx := c.Request.Context()

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction for deleting course phase %s: %w", coursePhaseID, err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	if err := qtx.DeleteInterviewSlotsByCoursePhase(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("failed to delete interview slots for course phase %s: %w", coursePhaseID, err)
	}
	if err := qtx.DeleteInterviewReviewsByCoursePhase(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("failed to delete interview reviews for course phase %s: %w", coursePhaseID, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit deletion of course phase %s: %w", coursePhaseID, err)
	}
	return nil
}
