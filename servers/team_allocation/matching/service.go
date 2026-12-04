// Package matching is the native team matching: configuration, constraints, the shared live draft,
// matching runs, and saving and publishing the result.
package matching

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
)

var (
	ErrInvalidInput   = errors.New("invalid input")
	ErrNotFound       = errors.New("not found")
	ErrRunActive      = errors.New("a matching run is already running for this phase")
	ErrRunNotDone     = errors.New("the matching run has no proposal to apply")
	ErrStale          = errors.New("stale")
	ErrUnsavedChanges = errors.New("unsaved changes")
	ErrCore           = errors.New("core request failed")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidInput, fmt.Sprintf(format, args...))
}

type MatchingService struct {
	queries      db.Queries
	conn         *pgxpool.Pool
	core         coreClient
	hub          *eventHub
	runs         *runRegistry
	participants *participantCache
}

func NewMatchingService(queries db.Queries, conn *pgxpool.Pool) *MatchingService {
	return &MatchingService{
		queries:      queries,
		conn:         conn,
		core:         coreClient{baseURL: sdkUtils.GetCoreUrl()},
		hub:          newEventHub(),
		runs:         newRunRegistry(),
		participants: &participantCache{entries: make(map[uuid.UUID]cachedParticipants)},
	}
}

// actorFromTokenUser names the caller for presence and event attribution.
func actorFromTokenUser(user keycloakTokenVerifier.TokenUser) matchingDTO.Actor {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		name = user.Email
	}
	return matchingDTO.Actor{UserID: user.ID, Name: name}
}

// inTx runs fn in one transaction with the phase's workspace row locked, which serializes every
// writer of the phase's draft, saved and published state.
func (s *MatchingService) inTx(ctx context.Context, coursePhaseID uuid.UUID, fn func(qtx *db.Queries, workspace db.MatchingWorkspace) error) error {
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("could not begin transaction: %w", err)
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	if err := qtx.EnsureMatchingWorkspace(ctx, coursePhaseID); err != nil {
		return fmt.Errorf("could not create the matching workspace: %w", err)
	}
	workspace, err := qtx.LockMatchingWorkspace(ctx, coursePhaseID)
	if err != nil {
		return fmt.Errorf("could not lock the matching workspace: %w", err)
	}
	if err := fn(qtx, workspace); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("could not commit: %w", err)
	}
	return nil
}

// IsPublished reports whether the phase's team allocation was published, which is when students
// may see their team.
func (s *MatchingService) IsPublished(ctx context.Context, coursePhaseID uuid.UUID) (bool, error) {
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	return workspace.Published, err
}

func (s *MatchingService) getWorkspaceRow(ctx context.Context, coursePhaseID uuid.UUID) (db.MatchingWorkspace, error) {
	workspace, err := s.queries.GetMatchingWorkspace(ctx, coursePhaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.MatchingWorkspace{CoursePhaseID: coursePhaseID}, nil
	}
	return workspace, err
}

func (s *MatchingService) phaseTeams(ctx context.Context, q *db.Queries, coursePhaseID uuid.UUID) (map[uuid.UUID]db.Team, []db.Team, error) {
	teams, err := q.GetTeamsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return nil, nil, fmt.Errorf("could not load the teams: %w", err)
	}
	byID := make(map[uuid.UUID]db.Team, len(teams))
	for _, team := range teams {
		byID[team.ID] = team
	}
	return byID, teams, nil
}
