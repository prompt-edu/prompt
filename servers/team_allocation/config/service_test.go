package config

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSurvey struct{ timeframeSet bool }

func (f fakeSurvey) GetSurveyTimeframe(context.Context, uuid.UUID) (surveyDTO.SurveyTimeframe, error) {
	return surveyDTO.SurveyTimeframe{TimeframeSet: f.timeframeSet}, nil
}

type fakeMatching struct{ config db.MatchingConfig }

func (f fakeMatching) GetConfig(context.Context, uuid.UUID) (db.MatchingConfig, error) {
	return f.config, nil
}

func TestPhaseConfigOnlyAsksForWhatTheSurveyUses(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	require.NoError(t, err)
	defer cleanup()
	coursePhaseID := uuid.New()

	tests := []struct {
		name     string
		config   db.MatchingConfig
		expected map[string]bool
	}{
		{"survey with skills", db.MatchingConfig{SurveyEnabled: true, SkillsEnabled: true},
			map[string]bool{"surveyTimeframe": false, "teams": false, "skills": false}},
		{"survey without skills", db.MatchingConfig{SurveyEnabled: true},
			map[string]bool{"surveyTimeframe": false, "teams": false, "skills": true}},
		{"no survey", db.MatchingConfig{SkillsEnabled: true},
			map[string]bool{"surveyTimeframe": true, "teams": false, "skills": true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewConfigService(*testDB.Queries, fakeSurvey{}, fakeMatching{test.config})
			config, err := service.GetPhaseConfig(ctx, coursePhaseID)
			require.NoError(t, err)
			assert.Equal(t, test.expected, config)
		})
	}

	require.NoError(t, testDB.Queries.CreateTeam(ctx, db.CreateTeamParams{ID: uuid.New(), Name: "Apollo", CoursePhaseID: coursePhaseID}))
	require.NoError(t, testDB.Queries.CreateSkill(ctx, db.CreateSkillParams{ID: uuid.New(), Name: "Swift", CoursePhaseID: coursePhaseID}))
	service := NewConfigService(*testDB.Queries, fakeSurvey{timeframeSet: true}, fakeMatching{db.MatchingConfig{SurveyEnabled: true, SkillsEnabled: true}})
	config, err := service.GetPhaseConfig(ctx, coursePhaseID)
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"surveyTimeframe": true, "teams": true, "skills": true}, config)
}
