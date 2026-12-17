package matching

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

// GetWorkspace returns everything the matching page needs in one response.
func (s *MatchingService) GetWorkspace(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (matchingDTO.Workspace, error) {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	students, attributes, err := s.loadStudents(ctx, authHeader, coursePhaseID, config)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	_, teams, err := s.phaseTeams(ctx, &s.queries, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	constraints, err := s.ListConstraints(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	valueLists, err := s.ListValueLists(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, fmt.Errorf("could not load the workspace: %w", err)
	}
	rows, err := s.queries.GetMatchingDraft(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, fmt.Errorf("could not load the draft: %w", err)
	}
	exclusions, err := s.queries.GetMatchingExclusions(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, fmt.Errorf("could not load the exclusions: %w", err)
	}
	run, err := s.GetRun(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}

	isParticipant := make(map[uuid.UUID]bool, len(students))
	ids := make([]uuid.UUID, 0, len(students))
	for _, student := range students {
		isParticipant[student.CourseParticipationID] = true
		ids = append(ids, student.CourseParticipationID)
	}
	s.rememberParticipants(coursePhaseID, isParticipant, ids)
	unsaved, unpublished, err := changeCounts(ctx, &s.queries, coursePhaseID, rows, isParticipant, ids)
	if err != nil {
		return matchingDTO.Workspace{}, err
	}
	placements := make([]matchingDTO.Placement, 0, len(rows))
	for _, row := range rows {
		if isParticipant[row.CourseParticipationID] {
			placements = append(placements, matchingDTO.PlacementFromDB(row))
		}
	}
	studentExclusions := make([]db.MatchingExclusion, 0, len(exclusions))
	for _, exclusion := range exclusions {
		if isParticipant[exclusion.CourseParticipationID] {
			studentExclusions = append(studentExclusions, exclusion)
		}
	}

	return matchingDTO.Workspace{
		Version:              workspace.Version,
		SavedVersion:         int8Ptr(workspace.SavedVersion),
		Published:            workspace.Published,
		LastSavedAt:          timePtr(workspace.LastSavedAt),
		LastPublishedAt:      timePtr(workspace.LastPublishedAt),
		LastRunAt:            timePtr(workspace.LastRunAt),
		ConstraintsChangedAt: timePtr(workspace.ConstraintsChangedAt),
		UnsavedChanges:       unsaved,
		UnpublishedChanges:   unpublished,
		Config:               matchingDTO.MatchingConfigFromDB(config),
		Teams:                matchingDTO.MatchingTeamsFromDB(teams),
		Constraints:          constraints,
		ValueLists:           valueLists,
		Attributes:           attributes,
		Students:             students,
		Placements:           placements,
		Exclusions:           matchingDTO.ExclusionsFromDB(studentExclusions),
		Run:                  run,
		Presence:             s.hub.presence(coursePhaseID),
	}, nil
}

func timePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func int8Ptr(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}

// GetMyPlacement returns what a student sees of their placement. It only reads the published state.
func (s *MatchingService) GetMyPlacement(ctx context.Context, coursePhaseID, courseParticipationID uuid.UUID) (matchingDTO.MyPlacement, error) {
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.MyPlacement{}, err
	}
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.MyPlacement{}, fmt.Errorf("could not load the workspace: %w", err)
	}
	placement := matchingDTO.MyPlacement{Published: workspace.Published, SurveyEnabled: config.SurveyEnabled, Status: "none"}
	if !workspace.Published || courseParticipationID == uuid.Nil {
		return placement, nil
	}
	row, err := s.queries.GetPublishedPlacement(ctx, db.GetPublishedPlacementParams{
		CoursePhaseID: coursePhaseID, CourseParticipationID: courseParticipationID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return placement, nil
	}
	if err != nil {
		return matchingDTO.MyPlacement{}, fmt.Errorf("could not load the published placement: %w", err)
	}

	switch {
	case row.TeamID.Valid:
		team, err := s.queries.GetTeamByCoursePhaseAndTeamID(ctx, db.GetTeamByCoursePhaseAndTeamIDParams{
			ID: uuid.UUID(row.TeamID.Bytes), CoursePhaseID: coursePhaseID,
		})
		if err != nil {
			return matchingDTO.MyPlacement{}, fmt.Errorf("could not load the team: %w", err)
		}
		members, err := s.queries.GetPublishedTeamMembers(ctx, db.GetPublishedTeamMembersParams{CoursePhaseID: coursePhaseID, TeamID: row.TeamID})
		if err != nil {
			return matchingDTO.MyPlacement{}, fmt.Errorf("could not load the team members: %w", err)
		}
		placement.Status = "team"
		placement.Team = &matchingDTO.PlacementTeam{ID: team.ID, Name: team.Name, Members: make([]matchingDTO.PlacementMember, 0, len(members))}
		for _, member := range members {
			placement.Team.Members = append(placement.Team.Members, matchingDTO.PlacementMember{
				FirstName: member.StudentFirstName, LastName: member.StudentLastName,
			})
		}
	case row.WaitlistPosition.Valid:
		placement.Status = "waitlist"
		if config.ShowWaitlistPosition {
			total, err := s.queries.CountPublishedWaitlist(ctx, coursePhaseID)
			if err != nil {
				return matchingDTO.MyPlacement{}, fmt.Errorf("could not count the waitlist: %w", err)
			}
			position, totalInt := int(row.WaitlistPosition.Int32), int(total)
			placement.WaitlistPosition, placement.WaitlistTotal = &position, &totalInt
		}
	}
	return placement, nil
}
