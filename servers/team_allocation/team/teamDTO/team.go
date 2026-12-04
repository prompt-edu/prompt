package teamDTO

import (
	"encoding/json"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

// Team adds the hard size bounds, which the shared team type has no fields for.
type Team struct {
	promptTypes.Team
	MinSize *int `json:"minSize"`
	MaxSize *int `json:"maxSize"`
}

func intPtr(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	v := int(value.Int32)
	return &v
}

func GetTeamDTOFromDBModel(dbTeam db.Team) Team {
	return Team{
		Team:    promptTypes.Team{ID: dbTeam.ID, Name: dbTeam.Name},
		MinSize: intPtr(dbTeam.MinSize),
		MaxSize: intPtr(dbTeam.MaxSize),
	}
}

func GetTeamDTOsFromDBModels(dbTeams []db.Team) []promptTypes.Team {
	teams := make([]promptTypes.Team, 0, len(dbTeams))
	for _, dbTeam := range dbTeams {
		teams = append(teams, GetTeamDTOFromDBModel(dbTeam).Team)
	}
	return teams
}

func GetTeamsWithMembersDTOFromDBModel(dbTeams []db.GetTeamsWithMembersRow) ([]Team, error) {
	teams := make([]Team, 0, len(dbTeams))
	for _, dbTeam := range dbTeams {
		t, err := GetTeamWithMembersDTOFromDBModel(dbTeam)
		if err != nil {
			return nil, err
		}
		teams = append(teams, t)
	}
	return teams, nil
}

func GetTeamWithMembersDTOFromDBModel(dbTeam db.GetTeamsWithMembersRow) (Team, error) {
	var members []promptTypes.Person
	var tutors []promptTypes.Person
	// unmarshal the JSON blob into your slice of structs
	if err := json.Unmarshal(dbTeam.TeamMembers, &members); err != nil {
		return Team{}, err
	}
	if err := json.Unmarshal(dbTeam.TeamTutors, &tutors); err != nil {
		return Team{}, err
	}

	return Team{
		Team: promptTypes.Team{
			ID:      dbTeam.ID,
			Name:    dbTeam.Name,
			Members: members,
			Tutors:  tutors,
		},
		MinSize: intPtr(dbTeam.MinSize),
		MaxSize: intPtr(dbTeam.MaxSize),
	}, nil
}
