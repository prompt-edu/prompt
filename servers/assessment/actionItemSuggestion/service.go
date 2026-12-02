// Package actionItemSuggestion condenses the feedback a student received in an assessment phase
// into action item suggestions for the reviewer, through the AI server. It only runs once the
// assessment is complete, so it cannot influence the grading decision, and it never writes into
// the assessment: the reviewer writes every action item.
package actionItemSuggestion

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prompt-edu/prompt-sdk/ai"
	"github.com/prompt-edu/prompt-sdk/promptTypes"
	"github.com/prompt-edu/prompt/servers/assessment/aiGateway"
	"github.com/prompt-edu/prompt/servers/assessment/coursePhaseConfig"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
)

var (
	ErrNotAvailable           = errors.New("AI is not available for this course phase")
	ErrAssessmentNotCompleted = errors.New("suggestions are only available once the assessment is complete")
	ErrNoFeedback             = errors.New("the student has no feedback items to condense")
	ErrPeopleUnavailable      = errors.New("the participants could not be loaded, so the feedback cannot be redacted")
)

// PeopleFetcher loads everyone whose identifiers must not reach the model: the phase's participants
// and the tutors of its teams.
type PeopleFetcher func(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]Person, error)

type ActionItemSuggestionService struct {
	queries db.Queries
	gateway *aiGateway.Gateway
	people  PeopleFetcher
}

func NewActionItemSuggestionService(queries db.Queries, gateway *aiGateway.Gateway, people PeopleFetcher) *ActionItemSuggestionService {
	return &ActionItemSuggestionService{queries: queries, gateway: gateway, people: people}
}

// PreparedCall is a call ready to send: its headers, its body and the feedback items its
// citations refer to.
type PreparedCall struct {
	Call    ai.Call
	Body    []byte
	Sources []Source
}

func (s *ActionItemSuggestionService) Prepare(ctx context.Context, authHeader string, coursePhaseID, courseParticipationID uuid.UUID) (PreparedCall, error) {
	completion, err := s.queries.GetAssessmentCompletion(ctx, db.GetAssessmentCompletionParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !completion.Completed) {
		return PreparedCall{}, ErrAssessmentNotCompleted
	}
	if err != nil {
		return PreparedCall{}, fmt.Errorf("failed to read the assessment completion: %w", err)
	}

	items, err := s.queries.ListFeedbackItemsAboutParticipantInPhase(ctx, db.ListFeedbackItemsAboutParticipantInPhaseParams{
		CourseParticipationID: courseParticipationID,
		CoursePhaseID:         coursePhaseID,
	})
	if err != nil {
		return PreparedCall{}, fmt.Errorf("failed to read the feedback items: %w", err)
	}
	if len(items) == 0 {
		return PreparedCall{}, ErrNoFeedback
	}

	providerKey, err := s.gateway.ProviderKey(ctx, coursePhaseID)
	if errors.Is(err, aiGateway.ErrNoProviderKey) {
		return PreparedCall{}, ErrNotAvailable
	}
	if err != nil {
		return PreparedCall{}, err
	}

	// Fail closed: without the participants the feedback cannot be redacted, so nothing is sent.
	people, err := s.people(ctx, authHeader, coursePhaseID)
	if err != nil {
		return PreparedCall{}, fmt.Errorf("%w: %v", ErrPeopleUnavailable, err)
	}
	sources := BuildSources(items, NewRedactor(courseParticipationID, people))
	body, err := ChatBody(s.gateway.Model(), sources)
	if err != nil {
		return PreparedCall{}, fmt.Errorf("failed to encode the chat completion: %w", err)
	}

	return PreparedCall{
		Call: ai.Call{
			ProviderKey:     providerKey,
			Feature:         Feature,
			Template:        Template,
			TemplateVersion: TemplateVersion,
			Subjects:        []uuid.UUID{courseParticipationID},
		},
		Body:    body,
		Sources: sources,
	}, nil
}

// FetchPeople is the PeopleFetcher main wires: the participants of the phase with their student
// data, and the members and tutors of its teams.
func FetchPeople(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]Person, error) {
	participations, err := coursePhaseConfig.GetParticipationsForCoursePhase(ctx, authHeader, coursePhaseID)
	if err != nil {
		return nil, err
	}
	teams, err := coursePhaseConfig.GetTeamsForCoursePhase(ctx, authHeader, coursePhaseID)
	if err != nil {
		return nil, err
	}

	people := make([]Person, 0, len(participations))
	for _, participation := range participations {
		student := participation.Student
		people = append(people, Person{
			ID:                  participation.CourseParticipationID,
			FirstName:           student.FirstName,
			LastName:            student.LastName,
			Email:               student.Email,
			UniversityLogin:     student.UniversityLogin,
			MatriculationNumber: student.MatriculationNumber,
		})
	}
	for _, team := range teams {
		people = appendTeamPeople(people, team.Members)
		people = appendTeamPeople(people, team.Tutors)
	}
	return people, nil
}

func appendTeamPeople(people []Person, persons []promptTypes.Person) []Person {
	for _, person := range persons {
		people = append(people, Person{
			ID:              person.ID,
			FirstName:       person.FirstName,
			LastName:        person.LastName,
			Email:           person.Email,
			UniversityLogin: person.UniversityLogin,
		})
	}
	return people
}
