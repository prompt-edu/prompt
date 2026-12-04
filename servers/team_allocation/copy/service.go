package copy

import (
	"context"
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	"github.com/prompt-edu/prompt-sdk/audit"
	promptTypes "github.com/prompt-edu/prompt-sdk/promptTypes"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	log "github.com/sirupsen/logrus"
)

// auditCopyAction names both the copy route and the event its handler records.
const auditCopyAction = "Copied course phase"

type CopyService struct {
	queries db.Queries
	conn    *pgxpool.Pool
}

func NewCopyService(queries db.Queries, conn *pgxpool.Pool) *CopyService {
	return &CopyService{
		queries: queries,
		conn:    conn,
	}
}

// HandlePhaseCopy implements promptTypes.PhaseCopyHandler.
func (s *CopyService) HandlePhaseCopy(c *gin.Context, req promptTypes.PhaseCopyRequest) error {
	// Core probes whether this service supports copying by posting a copy of a phase onto
	// itself, so that probe must not reach the audit log.
	if req.SourceCoursePhaseID == req.TargetCoursePhaseID {
		audit.Suppress(c)
		return nil
	}
	recordCopyAudit(c, req)

	return s.CopyPhase(c.Request.Context(), req.SourceCoursePhaseID, req.TargetCoursePhaseID)
}

// recordCopyAudit scopes the event to the target phase: the route sits outside :coursePhaseID,
// so an automatically captured event would carry no phase and never reach the course audit log.
func recordCopyAudit(c *gin.Context, req promptTypes.PhaseCopyRequest) {
	if req.TargetCoursePhaseID == uuid.Nil {
		return
	}
	audit.Record(c, audit.Event{
		Action:        auditCopyAction,
		EntityType:    "coursePhase",
		EntityID:      req.TargetCoursePhaseID.String(),
		CoursePhaseID: req.TargetCoursePhaseID.String(),
		Metadata:      map[string]any{"sourceCoursePhaseID": req.SourceCoursePhaseID.String()},
	})
}

func (s *CopyService) CopyPhase(ctx context.Context, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID) error {
	if sourceCoursePhaseID == targetCoursePhaseID {
		return nil
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)

	qtx := s.queries.WithTx(tx)

	skills, err := qtx.GetSkillsByCoursePhase(ctx, sourceCoursePhaseID)
	if err != nil {
		return err
	}

	// Copy skills to the new course phase
	skillKeys := make(map[string]string, len(skills))
	for _, skill := range skills {
		id := uuid.New()
		err := qtx.CreateSkill(ctx, db.CreateSkillParams{
			ID:            id,
			Name:          skill.Name,
			CoursePhaseID: targetCoursePhaseID,
		})
		if err != nil {
			return err
		}
		skillKeys[matching.SkillKeyPrefix+skill.ID.String()] = matching.SkillKeyPrefix + id.String()
	}

	if err := copyMatchingSetup(ctx, qtx, sourceCoursePhaseID, targetCoursePhaseID, skillKeys); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit phase copy: ", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// copyMatchingSetup copies what a lecturer set up before matching: the matching config (with a new
// lot seed), the teams with their sizes and the project constraints. Constraints added while
// matching belong to the old cohort and stay behind, like answers, the draft and the publish state.
// Skill keys in card attributes and constraints point at the copied skills.
func copyMatchingSetup(ctx context.Context, qtx *db.Queries, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID, skillKeys map[string]string) error {
	remapKey := func(key string) string {
		if copied, ok := skillKeys[key]; ok {
			return copied
		}
		return key
	}
	config, err := qtx.GetMatchingConfig(ctx, sourceCoursePhaseID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return fmt.Errorf("could not load the matching config: %w", err)
	default:
		cardAttributes := make([]string, 0, len(config.CardAttributes))
		for _, key := range config.CardAttributes {
			cardAttributes = append(cardAttributes, remapKey(key))
		}
		if err := qtx.CopyMatchingConfig(ctx, db.CopyMatchingConfigParams{
			TargetCoursePhaseID: targetCoursePhaseID,
			SourceCoursePhaseID: sourceCoursePhaseID,
			CardAttributes:      cardAttributes,
		}); err != nil {
			return fmt.Errorf("could not copy the matching config: %w", err)
		}
	}

	teams, err := qtx.GetTeamsByCoursePhase(ctx, sourceCoursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the teams: %w", err)
	}
	teamIDs := make(map[uuid.UUID]uuid.UUID, len(teams))
	for _, team := range teams {
		teamIDs[team.ID] = uuid.New()
		if err := qtx.CreateTeam(ctx, db.CreateTeamParams{
			ID:            teamIDs[team.ID],
			Name:          team.Name,
			CoursePhaseID: targetCoursePhaseID,
			MinSize:       team.MinSize,
			MaxSize:       team.MaxSize,
		}); err != nil {
			return fmt.Errorf("could not copy team %q: %w", team.Name, err)
		}
	}

	constraints, err := qtx.ListMatchingConstraints(ctx, sourceCoursePhaseID)
	if err != nil {
		return fmt.Errorf("could not load the constraints: %w", err)
	}
	for _, constraint := range constraints {
		if constraint.Origin != "project" {
			continue
		}
		remapped := make([]uuid.UUID, 0, len(constraint.TeamIds))
		for _, teamID := range constraint.TeamIds {
			remapped = append(remapped, teamIDs[teamID])
		}
		if _, err := qtx.CreateMatchingConstraint(ctx, db.CreateMatchingConstraintParams{
			ID:             uuid.New(),
			CoursePhaseID:  targetCoursePhaseID,
			TeamIds:        remapped,
			AttributeKey:   remapKey(constraint.AttributeKey),
			Operator:       constraint.Operator,
			AttributeValue: constraint.AttributeValue,
			MinCount:       constraint.MinCount,
			MaxCount:       constraint.MaxCount,
			Hard:           constraint.Hard,
			Weight:         constraint.Weight,
			Origin:         constraint.Origin,
			Active:         constraint.Active,
		}); err != nil {
			return fmt.Errorf("could not copy a constraint: %w", err)
		}
	}
	return nil
}
