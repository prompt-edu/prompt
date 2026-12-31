package mailing

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/prompt-edu/prompt/servers/core/mailing/mailingDTO"
	log "github.com/sirupsen/logrus"
)

var ErrManualMailValidation = errors.New("manual mail validation error")

func (s *MailingService) SendManualMailToParticipants(
	ctx context.Context,
	coursePhaseID uuid.UUID,
	request mailingDTO.SendManualMailRequest,
) (mailingDTO.ManualMailReport, error) {
	report := mailingDTO.ManualMailReport{
		SuccessfulEmails:    make([]string, 0),
		FailedEmails:        make([]string, 0),
		RequestedRecipients: 0,
	}

	if request.Subject == "" || request.Content == "" {
		return report, fmt.Errorf("%w: mailing template incomplete: subject or content is empty", ErrManualMailValidation)
	}

	recipientIDs := deduplicateUUIDList(request.RecipientCourseParticipationIDs)
	participants, err := s.queries.GetParticipantMailingInformationByIDs(
		ctx,
		db.GetParticipantMailingInformationByIDsParams{
			ID:      coursePhaseID,
			Column2: recipientIDs,
		},
	)
	if err != nil {
		return report, fmt.Errorf("failed to load mail recipients: %w", err)
	}
	report.RequestedRecipients = len(participants)

	courseMailingSettings, err := s.getSenderInformation(ctx, coursePhaseID)
	if err != nil {
		return report, fmt.Errorf("failed to get sender information: %w", err)
	}

	passedMailingInfo, err := s.queries.GetPassedMailingInformation(ctx, coursePhaseID)
	if err != nil {
		return report, fmt.Errorf("failed to load course mailing context: %w", err)
	}

	coursePhaseLink := s.buildCoursePhaseLink(ctx, coursePhaseID)

	for _, participant := range participants {
		if !participant.Email.Valid || participant.Email.String == "" {
			failedIdentifier := participant.UniversityLogin.String
			if failedIdentifier == "" {
				failedIdentifier = participant.MatriculationNumber.String
			}
			if failedIdentifier == "" {
				failedIdentifier = "missing-email"
			}
			log.WithField("coursePhaseID", coursePhaseID).
				WithField("courseParticipationID", participant.CourseParticipationID).
				Warn("Skipping manual mail recipient with missing email address")
			report.FailedEmails = append(report.FailedEmails, failedIdentifier)
			continue
		}

		placeholderMap := getStatusEmailPlaceholderValues(
			passedMailingInfo.CourseName,
			passedMailingInfo.CourseStartDate,
			passedMailingInfo.CourseEndDate,
			participant,
		)
		if coursePhaseLink != "" {
			placeholderMap["coursePhaseLink"] = coursePhaseLink
		}
		for key, value := range request.AdditionalPlaceholders {
			placeholderMap[key] = value
		}

		finalSubject := replacePlaceholders(request.Subject, placeholderMap)
		finalContent := replacePlaceholders(request.Content, placeholderMap)

		recipientEmail := participant.Email.String
		if err := s.sendMail(courseMailingSettings, recipientEmail, finalSubject, finalContent); err != nil {
			log.WithError(err).WithField("courseParticipationID", participant.CourseParticipationID).Warn("Failed to send manual mail to participant")
			report.FailedEmails = append(report.FailedEmails, recipientEmail)
			continue
		}
		report.SuccessfulEmails = append(report.SuccessfulEmails, recipientEmail)
	}

	report.SentAt = s.now()
	return report, nil
}

func (s *MailingService) buildCoursePhaseLink(ctx context.Context, coursePhaseID uuid.UUID) string {
	courseID, err := s.queries.GetCourseIDByCoursePhaseID(ctx, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).
			Warn("Failed to resolve course for manual mail course phase link")
		return ""
	}
	return fmt.Sprintf("%s/management/course/%s/%s", s.clientURL, courseID, coursePhaseID)
}

func deduplicateUUIDList(values []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(values))
	result := make([]uuid.UUID, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
