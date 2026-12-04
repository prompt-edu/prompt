package matching

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

func (s *MatchingService) ListConstraints(ctx context.Context, coursePhaseID uuid.UUID) ([]matchingDTO.Constraint, error) {
	rows, err := s.queries.ListMatchingConstraints(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the constraints: %w", err)
	}
	return matchingDTO.ConstraintsFromDB(rows), nil
}

func (s *MatchingService) CreateConstraint(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, input matchingDTO.ConstraintInput) (matchingDTO.Constraint, error) {
	if input.Origin != matchingDTO.OriginProject && input.Origin != matchingDTO.OriginMatching {
		return matchingDTO.Constraint{}, invalid("origin must be project or matching")
	}
	input, err := s.validateConstraint(ctx, authHeader, coursePhaseID, input)
	if err != nil {
		return matchingDTO.Constraint{}, err
	}
	row, err := s.queries.CreateMatchingConstraint(ctx, db.CreateMatchingConstraintParams{
		ID:             uuid.New(),
		CoursePhaseID:  coursePhaseID,
		TeamIds:        input.TeamIDs,
		AttributeKey:   input.AttributeKey,
		Operator:       input.Operator,
		AttributeValue: input.Value,
		MinCount:       Int4(input.Min),
		MaxCount:       Int4(input.Max),
		Hard:           input.Hard,
		Weight:         int32(input.Weight),
		Origin:         input.Origin,
		Active:         input.Active,
	})
	if err != nil {
		return matchingDTO.Constraint{}, fmt.Errorf("could not create the constraint: %w", err)
	}
	return matchingDTO.ConstraintFromDB(row), s.constraintsChanged(ctx, coursePhaseID)
}

func (s *MatchingService) UpdateConstraint(ctx context.Context, authHeader string, coursePhaseID, constraintID uuid.UUID, input matchingDTO.ConstraintInput) (matchingDTO.Constraint, error) {
	if _, err := s.queries.GetMatchingConstraint(ctx, db.GetMatchingConstraintParams{ID: constraintID, CoursePhaseID: coursePhaseID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return matchingDTO.Constraint{}, fmt.Errorf("%w: constraint %s", ErrNotFound, constraintID)
		}
		return matchingDTO.Constraint{}, fmt.Errorf("could not load the constraint: %w", err)
	}
	input, err := s.validateConstraint(ctx, authHeader, coursePhaseID, input)
	if err != nil {
		return matchingDTO.Constraint{}, err
	}
	row, err := s.queries.UpdateMatchingConstraint(ctx, db.UpdateMatchingConstraintParams{
		ID:             constraintID,
		CoursePhaseID:  coursePhaseID,
		TeamIds:        input.TeamIDs,
		AttributeKey:   input.AttributeKey,
		Operator:       input.Operator,
		AttributeValue: input.Value,
		MinCount:       Int4(input.Min),
		MaxCount:       Int4(input.Max),
		Hard:           input.Hard,
		Weight:         int32(input.Weight),
		Active:         input.Active,
	})
	if err != nil {
		return matchingDTO.Constraint{}, fmt.Errorf("could not update the constraint: %w", err)
	}
	return matchingDTO.ConstraintFromDB(row), s.constraintsChanged(ctx, coursePhaseID)
}

func (s *MatchingService) DeleteConstraint(ctx context.Context, coursePhaseID, constraintID uuid.UUID) error {
	deleted, err := s.queries.DeleteMatchingConstraint(ctx, db.DeleteMatchingConstraintParams{ID: constraintID, CoursePhaseID: coursePhaseID})
	if err != nil {
		return fmt.Errorf("could not delete the constraint: %w", err)
	}
	if deleted == 0 {
		return fmt.Errorf("%w: constraint %s", ErrNotFound, constraintID)
	}
	return s.constraintsChanged(ctx, coursePhaseID)
}

func (s *MatchingService) constraintsChanged(ctx context.Context, coursePhaseID uuid.UUID) error {
	if err := s.queries.TouchMatchingConstraintsChanged(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("could not mark the constraints as changed: %w", err)
	}
	s.emitWorkspace(ctx, coursePhaseID, "constraints")
	return nil
}

func (s *MatchingService) validateConstraint(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, input matchingDTO.ConstraintInput) (matchingDTO.ConstraintInput, error) {
	teamsByID, _, err := s.phaseTeams(ctx, &s.queries, coursePhaseID)
	if err != nil {
		return input, err
	}
	phaseTeams := make(map[uuid.UUID]bool, len(teamsByID))
	for id := range teamsByID {
		phaseTeams[id] = true
	}
	return ValidateConstraintInput(input, phaseTeams, s.AttributeKeyValidator(ctx, authHeader, coursePhaseID))
}

// ValidateConstraintInput checks a constraint against the phase's teams and attribute keys and
// returns it with its team list deduplicated. The origin is not checked: it only matters on create.
func ValidateConstraintInput(input matchingDTO.ConstraintInput, phaseTeams map[uuid.UUID]bool, checkKey func(string) error) (matchingDTO.ConstraintInput, error) {
	input.AttributeKey = strings.TrimSpace(input.AttributeKey)
	if input.AttributeKey == "" {
		return input, invalid("attributeKey is required")
	}
	if err := checkKey(input.AttributeKey); err != nil {
		return input, err
	}
	switch engine.Operator(input.Operator) {
	case engine.OpEq, engine.OpNeq:
		if input.AttributeKey != keyTeamSize && input.Value == "" {
			return input, invalid("value is required")
		}
	case engine.OpGte, engine.OpLte:
		if _, err := strconv.ParseFloat(input.Value, 64); err != nil && input.AttributeKey != keyTeamSize {
			return input, invalid("value must be a number for %s", input.Operator)
		}
	default:
		return input, invalid("operator must be eq, neq, gte or lte")
	}
	if input.Min == nil && input.Max == nil {
		return input, invalid("a constraint needs a min, a max or both")
	}
	if (input.Min != nil && *input.Min < 0) || (input.Max != nil && *input.Max < 0) {
		return input, invalid("min and max must not be negative")
	}
	// The counts are stored as INT
	if (input.Min != nil && *input.Min > math.MaxInt32) || (input.Max != nil && *input.Max > math.MaxInt32) {
		return input, invalid("min and max are too large")
	}
	if input.Min != nil && input.Max != nil && *input.Min > *input.Max {
		return input, invalid("min must not be larger than max")
	}
	if input.Weight < 1 || input.Weight > 100 {
		return input, invalid("weight must be between 1 and 100")
	}
	teamIDs := make([]uuid.UUID, 0, len(input.TeamIDs))
	seen := make(map[uuid.UUID]bool, len(input.TeamIDs))
	for _, teamID := range input.TeamIDs {
		if !phaseTeams[teamID] {
			return input, invalid("team %s does not belong to this course phase", teamID)
		}
		if !seen[teamID] {
			seen[teamID] = true
			teamIDs = append(teamIDs, teamID)
		}
	}
	input.TeamIDs = teamIDs
	return input, nil
}

// AttributeKeyValidator returns a check for constraint attribute keys. The keys every phase has
// pass without any lookup; survey skills are checked against the phase, and application answers
// against the attribute catalog, which is read from core at most once.
func (s *MatchingService) AttributeKeyValidator(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) func(string) error {
	var skills, catalog map[string]bool
	return func(key string) error {
		switch {
		case staticAttributeKeys[key]:
			return nil
		case strings.HasPrefix(key, SkillKeyPrefix):
			if skills == nil {
				rows, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
				if err != nil {
					return fmt.Errorf("could not load the skills: %w", err)
				}
				skills = make(map[string]bool, len(rows))
				for _, skill := range rows {
					skills[SkillKeyPrefix+skill.ID.String()] = true
				}
			}
			if skills[key] {
				return nil
			}
		case strings.HasPrefix(key, answerKeyPrefix):
			if catalog == nil {
				config, err := s.GetConfig(ctx, coursePhaseID)
				if err != nil {
					return err
				}
				_, attributes, err := s.loadStudents(ctx, authHeader, coursePhaseID, config)
				if err != nil {
					return err
				}
				catalog = make(map[string]bool, len(attributes))
				for _, attribute := range attributes {
					catalog[attribute.Key] = true
				}
			}
			if catalog[key] {
				return nil
			}
		}
		return invalid("unknown attribute %q", key)
	}
}

func Int4(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*value), Valid: true}
}
