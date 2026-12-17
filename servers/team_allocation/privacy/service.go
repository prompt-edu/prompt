package privacy

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	sdkAuth "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	"github.com/prompt-edu/prompt-sdk/utils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
)

// matchingRuns drops the matching runs the matching keeps in memory, which hold student attributes.
type matchingRuns interface {
	ForgetStudents(ids []uuid.UUID)
}

type TeamsPrivacyService struct {
	queries  db.Queries
	conn     *pgxpool.Pool
	matching matchingRuns
}

func NewTeamsPrivacyService(queries db.Queries, conn *pgxpool.Pool, matching matchingRuns) *TeamsPrivacyService {
	return &TeamsPrivacyService{
		queries:  queries,
		conn:     conn,
		matching: matching,
	}
}

func (s *TeamsPrivacyService) DataExportHandler(c *gin.Context, exp *utils.Export, subject sdkAuth.SubjectIdentifiers) error {
	exp.AddJSON("Team Allocation", "team_allocation.json", func() (any, error) {
		return s.queries.GetAllocationByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Team Preferences", "team_preferences.json", func() (any, error) {
		return s.queries.GetStudentTeamPreferenceResponseByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Skill Responses", "skill_responses.json", func() (any, error) {
		return s.queries.GetStudentSkillResponseByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Tutor Assignment", "tutor.json", func() (any, error) {
		return s.queries.GetTutorByCourseParticipationIDs(c, tutorIDs(subject))
	})
	exp.AddJSON("Matching Draft", "matching_draft.json", func() (any, error) {
		return s.queries.GetMatchingDraftByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Matching Exclusions", "matching_exclusions.json", func() (any, error) {
		return s.queries.GetMatchingExclusionByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Waitlist", "waitlist.json", func() (any, error) {
		return s.queries.GetWaitlistByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Published Placement", "published_placement.json", func() (any, error) {
		return s.queries.GetPublishedPlacementByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("Placement Mails", "publish_mail.json", func() (any, error) {
		return s.queries.GetPublishMailByCourseParticipationIDs(c, subject.CourseParticipationIDs)
	})
	exp.AddJSON("TEASE Draft", "tease_draft.json", func() (any, error) {
		rows, err := s.queries.GetTeaseWorkspaces(c)
		if err != nil {
			return nil, err
		}
		return teaseDraftEntries(rows, subject.CourseParticipationIDs), nil
	})
	return nil
}

func (s *TeamsPrivacyService) DataDeletionHandler(c *gin.Context, subject sdkAuth.SubjectIdentifiers) error {
	tx, err := s.conn.Begin(c)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, c)
	qtx := s.queries.WithTx(tx)

	if err := qtx.DeleteAllocationsByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeleteStudentTeamPreferenceResponseByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeleteStudentSkillResponseByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeleteTutorByCourseParticipationIDs(c, tutorIDs(subject)); err != nil {
		return err
	}
	if err := qtx.DeleteMatchingDraftByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeleteMatchingExclusionByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeleteWaitlistByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeletePublishedPlacementByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	if err := qtx.DeletePublishMailByCourseParticipationIDs(c, subject.CourseParticipationIDs); err != nil {
		return err
	}
	workspaces, err := qtx.GetTeaseWorkspaces(c)
	if err != nil {
		return err
	}
	for _, workspace := range workspaces {
		params, changed, err := withoutTeaseStudents(workspace, subject.CourseParticipationIDs)
		if err != nil {
			return err
		}
		if !changed {
			continue
		}
		if err := qtx.UpdateTeaseWorkspaceStudents(c, params); err != nil {
			return err
		}
	}

	if err := tx.Commit(c); err != nil {
		return err
	}
	s.matching.ForgetStudents(subject.CourseParticipationIDs)
	return nil
}

// tutorIDs lists the ids a tutor row of the subject can carry: a tutor imported From Course or
// through Search Students is stored under their student id, a course editor (a project lead, for
// example) under their Keycloak user id, and older rows under a course participation id. A
// re-import keeps the id a tutor already has, so a row can carry any of them whatever its source.
func tutorIDs(subject sdkAuth.SubjectIdentifiers) []uuid.UUID {
	ids := append([]uuid.UUID{}, subject.CourseParticipationIDs...)
	if subject.StudentID != uuid.Nil {
		ids = append(ids, subject.StudentID)
	}
	if subject.UserID != uuid.Nil {
		ids = append(ids, subject.UserID)
	}
	return ids
}
