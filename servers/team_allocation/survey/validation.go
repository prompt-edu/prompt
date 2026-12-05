package survey

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	log "github.com/sirupsen/logrus"
)

// ValidateStudentResponse validates the survey submission from a student against what the phase's
// matching config asks for. It returns ErrSurveyNotActive when the survey is off.
func (s *SurveyService) ValidateStudentResponse(ctx context.Context, coursePhaseID uuid.UUID, submission surveyDTO.StudentSurveyResponse) error {
	config, err := s.activeSurveyConfig(ctx, coursePhaseID)
	if err != nil {
		return err
	}
	validTeams, err := s.queries.GetTeamsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("failed to fetch teams: ", err)
		return fmt.Errorf("failed to fetch teams")
	}
	validSkills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("failed to fetch skills: ", err)
		return fmt.Errorf("failed to fetch skills")
	}
	return validateSubmission(config, validTeams, validSkills, submission)
}

func validateSubmission(config db.MatchingConfig, teams []db.Team, skills []db.Skill, submission surveyDTO.StudentSurveyResponse) error {
	if err := validateSkillResponses(config.SkillsEnabled, skills, submission.SkillResponses); err != nil {
		return err
	}
	return validateTeamPreferences(config, teams, submission.TeamPreferences)
}

// validateSkillResponses requires a rating for every skill when skills are on, and none otherwise.
func validateSkillResponses(skillsEnabled bool, skills []db.Skill, responses []surveyDTO.StudentSkillResponse) error {
	if !skillsEnabled {
		if len(responses) > 0 {
			return fmt.Errorf("this survey does not ask for skills")
		}
		return nil
	}
	validSkillIDs := make(map[uuid.UUID]bool, len(skills))
	for _, skill := range skills {
		validSkillIDs[skill.ID] = true
	}
	seen := make(map[uuid.UUID]bool, len(skills))
	for _, response := range responses {
		if !validSkillIDs[response.SkillID] {
			return fmt.Errorf("skill %s is not valid for this course phase", response.SkillID)
		}
		if seen[response.SkillID] {
			return fmt.Errorf("duplicate rating found for skill %s", response.SkillID)
		}
		switch response.SkillLevel {
		case db.SkillLevelVeryBad, db.SkillLevelBad, db.SkillLevelOk, db.SkillLevelGood, db.SkillLevelVeryGood:
		default:
			return fmt.Errorf("invalid skill level %q for skill %s", response.SkillLevel, response.SkillID)
		}
		seen[response.SkillID] = true
	}
	for _, skill := range skills {
		if !seen[skill.ID] {
			return fmt.Errorf("missing rating for skill %s", skill.ID)
		}
	}
	return nil
}

// validateTeamPreferences checks the ranking the preference mode asks for: none takes no ranking,
// top_k exactly min(topK, teams) distinct teams ranked 1..k, and all a full ranking of every team.
func validateTeamPreferences(config db.MatchingConfig, teams []db.Team, preferences []surveyDTO.StudentTeamPreferenceResponse) error {
	required := len(teams)
	switch config.PreferenceMode {
	case matching.PreferenceNone:
		required = 0
	case matching.PreferenceTopK:
		required = min(int(config.TopK), len(teams))
	}
	if len(preferences) != required {
		return fmt.Errorf("team preferences count (%d) does not match the %d teams to rank", len(preferences), required)
	}

	validTeamIDs := make(map[uuid.UUID]bool, len(teams))
	for _, team := range teams {
		validTeamIDs[team.ID] = true
	}
	seenTeams := make(map[uuid.UUID]bool, required)
	seenRanks := make(map[int]bool, required)
	for _, preference := range preferences {
		if !validTeamIDs[preference.TeamID] {
			return fmt.Errorf("team %s is not valid for this course phase", preference.TeamID)
		}
		if seenTeams[preference.TeamID] {
			return fmt.Errorf("team %s is ranked more than once", preference.TeamID)
		}
		seenTeams[preference.TeamID] = true
		if preference.Preference < 1 || int(preference.Preference) > required {
			return fmt.Errorf("invalid preference rank %d for team %s", preference.Preference, preference.TeamID)
		}
		if seenRanks[int(preference.Preference)] {
			return fmt.Errorf("duplicate preference rank %d found", preference.Preference)
		}
		seenRanks[int(preference.Preference)] = true
	}
	return nil
}
