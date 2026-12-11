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
)

// SurveyService encapsulates survey-related operations.
type SurveyService struct {
	queries db.Queries
	conn    *pgxpool.Pool
}

func NewSurveyService(queries db.Queries, conn *pgxpool.Pool) *SurveyService {
	return &SurveyService{
		queries: queries,
		conn:    conn,
	}
}

// GetSurveyForm returns available teams and skills if the survey has started.
func (s *SurveyService) GetSurveyForm(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyForm, error) {
	// Get survey timeframe
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyForm{}, fmt.Errorf("could not get survey timeframe: %w", err)
	}
	// Ensure survey has started.
	if time.Now().Before(timeframe.SurveyStart.Time) {
		return surveyDTO.SurveyForm{}, errors.New("survey has not started yet")
	}
	// Get teams and skills
	teams, err := s.queries.GetTeamsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyForm{}, fmt.Errorf("could not get teams: %w", err)
	}
	skills, err := s.queries.GetSkillsByCoursePhase(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyForm{}, fmt.Errorf("could not get skills: %w", err)
	}
	return surveyDTO.GetSurveyDataDTOFromDBModels(teams, skills, timeframe.SurveyDeadline.Time), nil
}

// GetStudentSurveyResponses returns any submitted survey answers for the student.
func (s *SurveyService) GetStudentSurveyResponses(ctx context.Context, courseParticipationID uuid.UUID, coursePhaseID uuid.UUID) (surveyDTO.StudentSurveyResponse, error) {
	teamResponses, err := s.queries.GetStudentTeamPreferences(ctx, db.GetStudentTeamPreferencesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return surveyDTO.StudentSurveyResponse{}, fmt.Errorf("could not get team preferences: %w", err)
	}
	skillResponses, err := s.queries.GetStudentSkillResponses(ctx, db.GetStudentSkillResponsesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return surveyDTO.StudentSurveyResponse{}, fmt.Errorf("could not get skill responses: %w", err)
	}
	return surveyDTO.GetStudentSurveyResponseDTOFromDBModels(teamResponses, skillResponses), nil
}

// SubmitSurveyResponses saves or overwrites the student's survey answers.
// It only accepts submissions before the survey_deadline.
func (s *SurveyService) SubmitSurveyResponses(ctx context.Context, courseParticipationID, coursePhaseID uuid.UUID, submission surveyDTO.StudentSurveyResponse) error {
	// Get survey timeframe to check deadline.
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil {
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

	// Delete any existing responses for this student.
	if err := qtx.DeleteStudentTeamPreferences(ctx, db.DeleteStudentTeamPreferencesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	}); err != nil {
		return fmt.Errorf("failed to delete existing team preferences: %w", err)
	}
	if err := qtx.DeleteStudentSkillResponses(ctx, db.DeleteStudentSkillResponsesParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	}); err != nil {
		return fmt.Errorf("failed to delete existing skill responses: %w", err)
	}

	// Insert new team preferences.
	for _, tp := range submission.TeamPreferences {
		err := qtx.InsertStudentTeamPreference(ctx, db.InsertStudentTeamPreferenceParams{
			CourseParticipationID: courseParticipationID,
			TeamID:                tp.TeamID,
			Preference:            tp.Preference,
		})
		if err != nil {
			return fmt.Errorf("failed to insert team preference: %w", err)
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
			return fmt.Errorf("failed to insert skill response: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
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
		return fmt.Errorf("failed to set survey timeframe: %w", err)
	}
	return nil
}

// GetSurveyStatistics returns aggregated team preference and skill distribution statistics.
func (s *SurveyService) GetSurveyStatistics(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyStatistics, error) {
	teamRows, err := s.queries.GetTeamPopularityStatistics(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyStatistics{}, fmt.Errorf("could not get team popularity statistics: %w", err)
	}
	teamCountRows, err := s.queries.GetTeamPreferenceCounts(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyStatistics{}, fmt.Errorf("could not get team preference counts: %w", err)
	}
	skillRows, err := s.queries.GetSkillDistributionStatistics(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyStatistics{}, fmt.Errorf("could not get skill distribution statistics: %w", err)
	}
	respondentCount, err := s.queries.CountSurveyRespondents(ctx, coursePhaseID)
	if err != nil {
		return surveyDTO.SurveyStatistics{}, fmt.Errorf("could not count survey respondents: %w", err)
	}
	return surveyDTO.GetSurveyStatisticsDTOFromDBModels(respondentCount, teamRows, teamCountRows, skillRows), nil
}

func (s *SurveyService) GetSurveyTimeframe(ctx context.Context, coursePhaseID uuid.UUID) (surveyDTO.SurveyTimeframe, error) {
	timeframe, err := s.queries.GetSurveyTimeframe(ctx, coursePhaseID)
	if err != nil && errors.Is(err, pgx.ErrNoRows) {
		return surveyDTO.SurveyTimeframe{TimeframeSet: false}, nil
	} else if err != nil {
		return surveyDTO.SurveyTimeframe{}, fmt.Errorf("could not get survey timeframe: %w", err)
	}
	return surveyDTO.GetSurveyTimeframeDTOFromDBModel(timeframe), nil
}
