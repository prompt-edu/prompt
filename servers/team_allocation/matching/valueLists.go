package matching

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

func (s *MatchingService) ListValueLists(ctx context.Context, coursePhaseID uuid.UUID) ([]matchingDTO.ValueList, error) {
	rows, err := s.queries.ListMatchingValueLists(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the value lists: %w", err)
	}
	return matchingDTO.ValueListsFromDB(rows), nil
}

func (s *MatchingService) CreateValueList(ctx context.Context, coursePhaseID uuid.UUID, input matchingDTO.ValueListInput) (matchingDTO.ValueList, error) {
	input, err := validateValueList(input)
	if err != nil {
		return matchingDTO.ValueList{}, err
	}
	row, err := s.queries.CreateMatchingValueList(ctx, db.CreateMatchingValueListParams{
		ID: uuid.New(), CoursePhaseID: coursePhaseID, Name: input.Name, AttributeKey: input.AttributeKey, Values: input.Values,
	})
	if err != nil {
		return matchingDTO.ValueList{}, valueListWriteError(err, input.Name)
	}
	s.emitWorkspace(ctx, coursePhaseID, "constraints")
	return matchingDTO.ValueListFromDB(row), nil
}

// UpdateValueList changes a list. New values change every constraint that uses the list, so they
// make a running or finished proposal stale.
func (s *MatchingService) UpdateValueList(ctx context.Context, coursePhaseID, listID uuid.UUID, input matchingDTO.ValueListInput) (matchingDTO.ValueList, error) {
	input, err := validateValueList(input)
	if err != nil {
		return matchingDTO.ValueList{}, err
	}
	previous, err := s.getValueList(ctx, coursePhaseID, listID)
	if err != nil {
		return matchingDTO.ValueList{}, err
	}
	row, err := s.queries.UpdateMatchingValueList(ctx, db.UpdateMatchingValueListParams{
		ID: listID, CoursePhaseID: coursePhaseID, Name: input.Name, AttributeKey: input.AttributeKey, Values: input.Values,
	})
	if err != nil {
		return matchingDTO.ValueList{}, valueListWriteError(err, input.Name)
	}
	list := matchingDTO.ValueListFromDB(row)
	if slices.Equal(previous.Values, row.Values) {
		s.emitWorkspace(ctx, coursePhaseID, "constraints")
		return list, nil
	}
	users, err := s.constraintsUsing(ctx, coursePhaseID, listID)
	if err != nil {
		return matchingDTO.ValueList{}, err
	}
	if len(users) == 0 {
		s.emitWorkspace(ctx, coursePhaseID, "constraints")
		return list, nil
	}
	return list, s.constraintsChanged(ctx, coursePhaseID)
}

// DeleteValueList removes a list that no constraint uses.
func (s *MatchingService) DeleteValueList(ctx context.Context, coursePhaseID, listID uuid.UUID) error {
	list, err := s.getValueList(ctx, coursePhaseID, listID)
	if err != nil {
		return err
	}
	users, err := s.constraintsUsing(ctx, coursePhaseID, listID)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return s.valueListInUse(ctx, coursePhaseID, list.Name, users)
	}
	if _, err := s.queries.DeleteMatchingValueList(ctx, db.DeleteMatchingValueListParams{ID: listID, CoursePhaseID: coursePhaseID}); err != nil {
		return fmt.Errorf("could not delete the value list: %w", err)
	}
	s.emitWorkspace(ctx, coursePhaseID, "constraints")
	return nil
}

func (s *MatchingService) getValueList(ctx context.Context, coursePhaseID, listID uuid.UUID) (db.MatchingValueList, error) {
	list, err := s.queries.GetMatchingValueList(ctx, db.GetMatchingValueListParams{ID: listID, CoursePhaseID: coursePhaseID})
	if errors.Is(err, pgx.ErrNoRows) {
		return list, fmt.Errorf("%w: value list %s", ErrNotFound, listID)
	}
	if err != nil {
		return list, fmt.Errorf("could not load the value list: %w", err)
	}
	return list, nil
}

func (s *MatchingService) constraintsUsing(ctx context.Context, coursePhaseID, listID uuid.UUID) ([]db.MatchingConstraint, error) {
	users, err := s.queries.ListConstraintsUsingValueList(ctx, db.ListConstraintsUsingValueListParams{
		CoursePhaseID: coursePhaseID, ValueListID: listID.String(),
	})
	if err != nil {
		return nil, fmt.Errorf("could not load the constraints using the value list: %w", err)
	}
	return users, nil
}

// valueListInUse names the projects whose constraints use the list.
func (s *MatchingService) valueListInUse(ctx context.Context, coursePhaseID uuid.UUID, name string, users []db.MatchingConstraint) error {
	teamsByID, _, err := s.phaseTeams(ctx, &s.queries, coursePhaseID)
	if err != nil {
		return err
	}
	var projects []string
	for _, constraint := range users {
		if len(constraint.TeamIds) == 0 {
			projects = []string{"every project"}
			break
		}
		for _, id := range constraint.TeamIds {
			if team, ok := teamsByID[id]; ok && !slices.Contains(projects, team.Name) {
				projects = append(projects, team.Name)
			}
		}
	}
	slices.Sort(projects)
	return fmt.Errorf("%w: The list %q is used by constraints of %s. Remove them first.", ErrInUse, name, strings.Join(projects, ", "))
}

func valueListWriteError(err error, name string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return invalid("a list named %q exists already", name)
	}
	return fmt.Errorf("could not save the value list: %w", err)
}
