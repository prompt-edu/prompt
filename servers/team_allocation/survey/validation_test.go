package survey

import (
	"testing"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	"github.com/stretchr/testify/assert"
)

func TestValidateSubmissionPerPreferenceMode(t *testing.T) {
	teams := []db.Team{{ID: uuid.New()}, {ID: uuid.New()}, {ID: uuid.New()}}
	skills := []db.Skill{{ID: uuid.New()}}
	ratings := []surveyDTO.StudentSkillResponse{{SkillID: skills[0].ID, SkillLevel: db.SkillLevelGood}}
	ranking := func(ids ...int) []surveyDTO.StudentTeamPreferenceResponse {
		preferences := make([]surveyDTO.StudentTeamPreferenceResponse, 0, len(ids))
		for rank, index := range ids {
			preferences = append(preferences, surveyDTO.StudentTeamPreferenceResponse{TeamID: teams[index].ID, Preference: int32(rank + 1)})
		}
		return preferences
	}
	config := func(mode string, topK int32, skillsEnabled bool) db.MatchingConfig {
		return db.MatchingConfig{PreferenceMode: mode, TopK: topK, SkillsEnabled: skillsEnabled}
	}

	tests := []struct {
		name       string
		config     db.MatchingConfig
		submission surveyDTO.StudentSurveyResponse
		valid      bool
	}{
		{"all ranks every team", config("all", 3, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(2, 0, 1), SkillResponses: ratings}, true},
		{"all misses a team", config("all", 3, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(2, 0), SkillResponses: ratings}, false},
		{"top_k ranks k teams", config("top_k", 2, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(1, 2), SkillResponses: ratings}, true},
		{"top_k ranks too many", config("top_k", 2, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(0, 1, 2), SkillResponses: ratings}, false},
		{"top_k above the team count", config("top_k", 5, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(0, 1, 2), SkillResponses: ratings}, true},
		{"none takes no ranking", config("none", 3, true), surveyDTO.StudentSurveyResponse{SkillResponses: ratings}, true},
		{"none with a ranking", config("none", 3, true), surveyDTO.StudentSurveyResponse{TeamPreferences: ranking(0), SkillResponses: ratings}, false},
		{"skills off takes no ratings", config("none", 3, false), surveyDTO.StudentSurveyResponse{}, true},
		{"skills off with ratings", config("none", 3, false), surveyDTO.StudentSurveyResponse{SkillResponses: ratings}, false},
		{"skills on without ratings", config("none", 3, true), surveyDTO.StudentSurveyResponse{}, false},
		{"team ranked twice", config("top_k", 2, true), surveyDTO.StudentSurveyResponse{TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{
			{TeamID: teams[0].ID, Preference: 1}, {TeamID: teams[0].ID, Preference: 2}}, SkillResponses: ratings}, false},
		{"rank out of range", config("top_k", 2, true), surveyDTO.StudentSurveyResponse{TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{
			{TeamID: teams[0].ID, Preference: 1}, {TeamID: teams[1].ID, Preference: 3}}, SkillResponses: ratings}, false},
		{"unknown skill level", config("none", 3, true), surveyDTO.StudentSurveyResponse{SkillResponses: []surveyDTO.StudentSkillResponse{
			{SkillID: skills[0].ID, SkillLevel: "god mode"}}}, false},
		{"unknown team", config("top_k", 1, true), surveyDTO.StudentSurveyResponse{TeamPreferences: []surveyDTO.StudentTeamPreferenceResponse{
			{TeamID: uuid.New(), Preference: 1}}, SkillResponses: ratings}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateSubmission(test.config, teams, skills, test.submission)
			if test.valid {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}
}
