package timeframe

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/self_team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/self_team_allocation/timeframe/timeframeDTO"
)

type TimeframeService struct {
	queries db.Queries
}

func NewTimeframeService(queries db.Queries) *TimeframeService {
	return &TimeframeService{
		queries: queries,
	}
}

func (s *TimeframeService) GetTimeframe(ctx context.Context, coursePhaseID uuid.UUID) (timeframeDTO.Timeframe, error) {
	timeframe, err := s.queries.GetTimeframe(ctx, coursePhaseID)
	if err != nil && errors.Is(err, sql.ErrNoRows) {
		return timeframeDTO.Timeframe{TimeframeSet: false}, nil
	} else if err != nil {
		return timeframeDTO.Timeframe{}, fmt.Errorf("could not get timeframe: %w", err)
	}
	return timeframeDTO.GetTimeframeDTOFromDBModel(timeframe), nil
}

func (s *TimeframeService) SetTimeframe(ctx context.Context, coursePhaseID uuid.UUID, startTime, endTime time.Time) error {
	if !startTime.Before(endTime) {
		return errors.New("team allocation end date must be before start date")
	}

	startTimestamp := pgtype.Timestamptz{Time: startTime, Valid: true}
	deadlineTimestamp := pgtype.Timestamptz{Time: endTime, Valid: true}

	err := s.queries.SetTimeframe(ctx, db.SetTimeframeParams{
		CoursePhaseID: coursePhaseID,
		Starttime:     startTimestamp,
		Endtime:       deadlineTimestamp,
	})
	if err != nil {
		return fmt.Errorf("failed to set timeframe: %w", err)
	}

	return nil
}
