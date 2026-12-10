package surveyDTO

import (
	"time"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/skills/skillDTO"
)

// SurveyTeam is a project as students see it when they rank the projects.
type SurveyTeam struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
}

type SurveyForm struct {
	Teams    []SurveyTeam     `json:"teams"`
	Skills   []skillDTO.Skill `json:"skills"`
	Deadline time.Time        `json:"deadline"`
	// PreferenceMode is none, top_k (rank exactly min(topK, teams) teams) or all (rank every team).
	PreferenceMode string `json:"preferenceMode" enums:"none,top_k,all"`
	TopK           int    `json:"topK"`
	SkillsEnabled  bool   `json:"skillsEnabled"`
}

func GetSurveyDataDTOFromDBModels(teams []db.Team, skills []db.Skill, deadline time.Time) SurveyForm {
	teamsDTO := make([]SurveyTeam, 0, len(teams))
	for _, team := range teams {
		teamsDTO = append(teamsDTO, SurveyTeam{ID: team.ID, Name: team.Name, Description: team.Description})
	}
	skillsDTO := skillDTO.GetSkillDTOsFromDBModels(skills)

	return SurveyForm{
		Teams:    teamsDTO,
		Skills:   skillsDTO,
		Deadline: deadline.UTC(),
	}
}
