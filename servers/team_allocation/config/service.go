package config

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
)

type surveyTimeframeProvider interface {
	GetSurveyTimeframe(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyTimeframe, error)
}

type matchingConfigProvider interface {
	GetConfig(ctx context.Context, coursePhaseID uuid.UUID) (db.MatchingConfig, error)
}

type ConfigService struct {
	queries  db.Queries
	survey   surveyTimeframeProvider
	matching matchingConfigProvider
}

func NewConfigService(queries db.Queries, survey surveyTimeframeProvider, matching matchingConfigProvider) *ConfigService {
	return &ConfigService{
		queries:  queries,
		survey:   survey,
		matching: matching,
	}
}

// HandlePhaseConfig implements promptTypes.PhaseConfigHandler.
func (s *ConfigService) HandlePhaseConfig(c *gin.Context) (map[string]bool, error) {
	coursePhaseID, err := uuid.Parse(c.Param("coursePhaseID"))
	if err != nil {
		return nil, err
	}

	return s.GetPhaseConfig(c.Request.Context(), coursePhaseID)
}

// GetPhaseConfig reports what the phase still needs. The survey timeframe and the skills only count
// when the matching config asks for them; otherwise they are reported as complete.
func (s *ConfigService) GetPhaseConfig(ctx context.Context, coursePhaseID uuid.UUID) (map[string]bool, error) {
	config, err := s.matching.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	surveyTimeframe, err := s.survey.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}

	teams, err := s.queries.GetTeamsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	teamsExist := len(teams) > 0

	skills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, err
	}
	skillsExist := len(skills) > 0

	return map[string]bool{
		"surveyTimeframe": !config.SurveyEnabled || surveyTimeframe.TimeframeSet,
		"teams":           teamsExist,
		"skills":          !config.SurveyEnabled || !config.SkillsEnabled || skillsExist,
	}, nil
}
