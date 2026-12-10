package survey

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/survey/surveyDTO"
	log "github.com/sirupsen/logrus"
)

// ErrSurveyNotActive means the phase's matching config switched the survey off.
var ErrSurveyNotActive = errors.New("survey not active")

// matchingConfigProvider gives the survey the phase's matching config, which decides whether there
// is a survey and what it asks.
type matchingConfigProvider interface {
	GetConfig(ctx context.Context, coursePhaseID uuid.UUID) (db.MatchingConfig, error)
}

// SurveyService encapsulates survey-related operations.
type SurveyService struct {
	queries  db.Queries
	conn     *pgxpool.Pool
	matching matchingConfigProvider
}

func NewSurveyService(queries db.Queries, conn *pgxpool.Pool, matching matchingConfigProvider) *SurveyService {
	return &SurveyService{
		queries:  queries,
		conn:     conn,
		matching: matching,
	}
}

// activeSurveyConfig returns the matching config, or ErrSurveyNotActive when the survey is off.
func (s *SurveyService) activeSurveyConfig(ctx context.Context, coursePhaseID uuid.UUID) (db.MatchingConfig, error) {
	config, err := s.matching.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return db.MatchingConfig{}, err
	}
	if !config.SurveyEnabled {
		return db.MatchingConfig{}, ErrSurveyNotActive
	}
	return config, nil
}

// GetSurveyForm returns available teams and skills if the survey has started.
func (s *SurveyService) GetSurveyForm(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyForm, error) {
	config, err := s.activeSurveyConfig(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyForm{}, err
	}
	// Get survey timeframe
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get survey timeframe: ", err)
		return surveyDTO.SurveyForm{}, fmt.Errorf("could not get survey timeframe: %w", err)
	}
	// Ensure survey has started.
	if time.Now().Before(timeframe.SurveyStart.Time) {
		return surveyDTO.SurveyForm{}, errors.New("survey has not started yet")
	}
	// Get teams and skills
	teams, err := s.queries.GetTeamsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get teams: ", err)
		return surveyDTO.SurveyForm{}, errors.New("could not get teams")
	}
	skills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get skills: ", err)
		return surveyDTO.SurveyForm{}, errors.New("could not get skills")
	}
	if !config.SkillsEnabled {
		skills = nil
	}
	form := surveyDTO.GetSurveyDataDTOFromDBModels(teams, skills, timeframe.SurveyDeadline.Time)
	form.PreferenceMode = config.PreferenceMode
	form.TopK = int(config.TopK)
	form.SkillsEnabled = config.SkillsEnabled
	return form, nil
}

// GetStudentSurveyResponses returns any submitted survey answers for the student.
func (s *SurveyService) GetStudentSurveyResponses(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID) (surveyDTO.StudentSurveyResponse, error) {
	teamResponses, err := s.queries.GetStudentTeamPreferences(ctx, db.GetStudentTeamPreferencesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not get team preferences: ", err)
		return surveyDTO.StudentSurveyResponse{}, errors.New("could not get team preferences")
	}
	skillResponses, err := s.queries.GetStudentSkillResponses(ctx, db.GetStudentSkillResponsesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		log.Error("could not get skill responses: ", err)
		return surveyDTO.StudentSurveyResponse{}, errors.New("could not get skill responses")
	}
	return surveyDTO.GetStudentSurveyResponseDTOFromDBModels(teamResponses, skillResponses), nil
}

// SubmitSurveyResponses saves or overwrites the student's survey answers.
// It only accepts submissions before the survey_deadline.
func (s *SurveyService) SubmitSurveyResponses(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID, submission surveyDTO.StudentSurveyResponse) error {
	// Get survey timeframe to check deadline.
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get survey timeframe: ", err)
		return fmt.Errorf("could not get survey timeframe: %w", err)
	}
	if time.Now().Before(timeframe.SurveyStart.Time) {
		return errors.New("survey has not started yet")
	}
	if time.Now().After(timeframe.SurveyDeadline.Time) {
		return errors.New("survey deadline has passed")
	}

	// Begin transaction.
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	// Without it, parallel submissions with disjoint teams both commit and the student keeps both rankings.
	if err := qtx.LockSurveySubmission(ctx, db.LockSurveySubmissionParams{
		CoursePhaseID:         coursePhaseID,
		CourseParticipationID: courseParticipationID,
	}); err != nil {
		return err
	}

	// Delete any existing responses for this student.
	if err := qtx.DeleteStudentTeamPreferences(ctx, db.DeleteStudentTeamPreferencesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	}); err != nil {
		log.Error("failed to delete existing team preferences: ", err)
		return errors.New("failed to delete existing team preferences")
	}
	if err := qtx.DeleteStudentSkillResponses(ctx, db.DeleteStudentSkillResponsesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	}); err != nil {
		log.Error("failed to delete existing skill responses: ", err)
		return errors.New("failed to delete existing skill responses")
	}

	// Insert new team preferences.
	for _, tp := range submission.TeamPreferences {
		err := qtx.InsertStudentTeamPreference(ctx, db.InsertStudentTeamPreferenceParams{
			CourseParticipationID: courseParticipationID,
			TeamID:                tp.TeamID,
			Preference:            tp.Preference,
		})
		if err != nil {
			log.Error("failed to insert team preference: ", err)
			return errors.New("failed to insert team preference")
		}
	}

	// Insert new skill responses.
	for _, sr := range submission.SkillResponses {
		err := qtx.InsertStudentSkillResponse(ctx, db.InsertStudentSkillResponseParams{
			CourseParticipationID: courseParticipationID,
			SkillID:               sr.SkillID,
			SkillLevel:            sr.SkillLevel,
		})
		if err != nil {
			log.Error("failed to insert skill response: ", err)
			return errors.New("failed to insert skill response")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Error("failed to commit transaction: ", err)
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// SetSurveyTimeframe sets (or updates) the survey start and deadline for a course phase.
// It returns an error if surveyStart is not before surveyDeadline.
func (s *SurveyService) SetSurveyTimeframe(ctx context.Context, coursePhaseID uuid.UUID, surveyStart, surveyDeadline time.Time) error {
	if !surveyStart.Before(surveyDeadline) {
		return errors.New("survey start must be before survey deadline")
	}

	startTimestamp := pgtype.Timestamptz{Time: surveyStart, Valid: true}
	deadlineTimestamp := pgtype.Timestamptz{Time: surveyDeadline, Valid: true}

	err := s.queries.SetSurveyTimeframe(ctx, db.SetSurveyTimeframeParams{
		CoursePhaseID:  coursePhaseID,
		SurveyStart:    startTimestamp,
		SurveyDeadline: deadlineTimestamp,
	})
	if err != nil {
		log.Error("failed to set survey timeframe: ", err)
		return errors.New("failed to set survey timeframe")
	}
	return nil
}

// GetSurveyStatistics returns aggregated team preference and skill distribution statistics.
func (s *SurveyService) GetSurveyStatistics(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyStatistics, error) {
	teamRows, err := s.queries.GetTeamPopularityStatistics(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get team popularity statistics: ", err)
		return surveyDTO.SurveyStatistics{}, errors.New("could not get team popularity statistics")
	}
	teamCountRows, err := s.queries.GetTeamPreferenceCounts(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get team preference counts: ", err)
		return surveyDTO.SurveyStatistics{}, errors.New("could not get team preference counts")
	}
	skillRows, err := s.queries.GetSkillDistributionStatistics(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not get skill distribution statistics: ", err)
		return surveyDTO.SurveyStatistics{}, errors.New("could not get skill distribution statistics")
	}
	respondentCount, err := s.queries.CountSurveyRespondents(ctx, coursePhaseID)
	if err != nil {
		log.Error("could not count survey respondents: ", err)
		return surveyDTO.SurveyStatistics{}, errors.New("could not count survey respondents")
	}
	config, err := s.matching.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyStatistics{}, err
	}
	statistics := surveyDTO.GetSurveyStatisticsDTOFromDBModels(respondentCount, teamRows, teamCountRows, skillRows)
	statistics.PreferenceMode = config.PreferenceMode
	statistics.TopK = int(config.TopK)
	return statistics, nil
}

func (s *SurveyService) GetSurveyTimeframe(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyTimeframe, error) {
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return surveyDTO.SurveyTimeframe{TimeframeSet: false}, nil
	} else if err != nil {
		log.Error("could not get survey timeframe: ", err)
		return surveyDTO.SurveyTimeframe{}, errors.New("could not get survey timeframe")
	}
	return surveyDTO.GetSurveyTimeframeDTOFromDBModel(timeframe), nil
}
