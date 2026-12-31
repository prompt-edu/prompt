package scoreLevel

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/prompt-edu/prompt/servers/assessment/assessments/scoreLevel/scoreLevelDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
)

type ScoreLevelService struct {
	queries db.Queries
}

func NewScoreLevelService(queries db.Queries) *ScoreLevelService {
	return &ScoreLevelService{
		queries: queries,
	}
}

func (s *ScoreLevelService) GetAllScoreLevels(ctx context.Context, coursePhaseID uuid.UUID) ([]scoreLevelDTO.ScoreLevelWithParticipation, error) {
	dbScoreLevels, err := s.queries.GetAllScoreLevels(ctx, coursePhaseID)
	if err != nil {
		return []scoreLevelDTO.ScoreLevelWithParticipation{}, fmt.Errorf("error fetching score levels from database: %w", err)
	}
	scoreLevels := scoreLevelDTO.GetScoreLevelsFromDBScoreLevels(dbScoreLevels)

	return scoreLevels, nil
}

func (s *ScoreLevelService) GetScoreLevelByCourseParticipationID(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (db.ScoreLevel, error) {
	dbScoreLevel, err := s.queries.GetScoreLevelByCourseParticipationID(ctx, db.GetScoreLevelByCourseParticipationIDParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return db.ScoreLevelVeryBad, fmt.Errorf("error fetching score level from database: %w", err)
	}

	return db.ScoreLevel(dbScoreLevel), nil
}

func (s *ScoreLevelService) GetStudentScore(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID) (scoreLevelDTO.StudentScore, error) {
	studentScoreWithLevel, err := s.queries.GetStudentScoreWithLevel(ctx, db.GetStudentScoreWithLevelParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return scoreLevelDTO.StudentScore{}, fmt.Errorf("error fetching student score with level from database: %w", err)
	}
	scoreNumeric, err := studentScoreWithLevel.ScoreNumeric.Float64Value()
	if err != nil {
		return scoreLevelDTO.StudentScore{}, fmt.Errorf("error converting score to float64: %w", err)
	}

	return scoreLevelDTO.StudentScore{
		ScoreLevel:   scoreLevelDTO.MapDBScoreLevelToDTO(db.ScoreLevel(studentScoreWithLevel.ScoreLevel)),
		ScoreNumeric: scoreNumeric,
	}, nil
}
