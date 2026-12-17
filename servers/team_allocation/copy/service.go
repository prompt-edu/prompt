package copy

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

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

// answerKeys pairs the application questions of a phase with those of its copy.
type answerKeys interface {
	CopiedAnswerKeys(authHeader string, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID) (map[string]string, error)
}

type CopyService struct {
	queries db.Queries
	conn    *pgxpool.Pool
	answers answerKeys
}

func NewCopyService(queries db.Queries, conn *pgxpool.Pool, answers answerKeys) *CopyService {
	return &CopyService{
		queries: queries,
		conn:    conn,
		answers: answers,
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

	answerKeys, err := s.answers.CopiedAnswerKeys(c.GetHeader("Authorization"), req.SourceCoursePhaseID, req.TargetCoursePhaseID)
	if err != nil {
		// The rest of the setup is worth more than the answers on the cards, so the copy goes on without them
		log.WithError(err).Warn("could not pair the application questions, the copy drops them from the card attributes")
	}
	return s.CopyPhase(c.Request.Context(), req.SourceCoursePhaseID, req.TargetCoursePhaseID, answerKeys)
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

// CopyPhase copies the skills and the matching setup. answerKeys maps the answer keys of the source
// phase to those of the target phase.
func (s *CopyService) CopyPhase(ctx context.Context, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID, answerKeys map[string]string) error {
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

	// Every attribute key that gets a new name in the copy: the answer keys and the skill keys
	copiedKeys := make(map[string]string, len(answerKeys)+len(skills))
	maps.Copy(copiedKeys, answerKeys)

	// Copy skills to the new course phase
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
		copiedKeys[matching.SkillKeyPrefix+skill.ID.String()] = matching.SkillKeyPrefix + id.String()
	}

	if err := copyMatchingSetup(ctx, qtx, sourceCoursePhaseID, targetCoursePhaseID, copiedKeys); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("could not commit phase copy: ", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

// copyMatchingSetup copies the general settings, which are the matching config with a new lot seed
// and the value lists. Teams change with every run of a course, so teams, constraints, answers, the
// draft and the publish state stay behind. Skill and answer keys in the card attributes point at the
// copied skills and questions.
func copyMatchingSetup(ctx context.Context, qtx *db.Queries, sourceCoursePhaseID, targetCoursePhaseID uuid.UUID, copiedKeys map[string]string) error {
	if err := qtx.CopyMatchingValueLists(ctx, db.CopyMatchingValueListsParams{
		TargetCoursePhaseID: targetCoursePhaseID,
		SourceCoursePhaseID: sourceCoursePhaseID,
	}); err != nil {
		return fmt.Errorf("could not copy the value lists: %w", err)
	}
	config, err := qtx.GetMatchingConfig(ctx, sourceCoursePhaseID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return fmt.Errorf("could not load the matching config: %w", err)
	default:
		cardAttributes := make([]string, 0, len(config.CardAttributes))
		for _, key := range config.CardAttributes {
			copied, ok := copiedKeys[key]
			switch {
			case ok:
				key = copied
			case namesQuestionID(key):
				// The copied course has no such question, and the id of the source course means nothing there
				continue
			}
			cardAttributes = append(cardAttributes, key)
		}
		if err := qtx.CopyMatchingConfig(ctx, db.CopyMatchingConfigParams{
			TargetCoursePhaseID: targetCoursePhaseID,
			SourceCoursePhaseID: sourceCoursePhaseID,
			CardAttributes:      cardAttributes,
		}); err != nil {
			return fmt.Errorf("could not copy the matching config: %w", err)
		}
	}
	return nil
}

// namesQuestionID tells an answer key by question id from the older ones by access key, which a
// copy keeps.
func namesQuestionID(key string) bool {
	id, isAnswer := strings.CutPrefix(key, matching.AnswerKeyPrefix)
	return isAnswer && uuid.Validate(id) == nil
}
