package matching

import (
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/prompt-edu/prompt/servers/team_allocation/coreRequests"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	log "github.com/sirupsen/logrus"
)

const passStatusPassed = "passed"
const passStatusFailed = "failed"

func (s *MatchingService) participantIDs(authHeader string, coursePhaseID uuid.UUID) (map[uuid.UUID]coreRequests.Participant, map[uuid.UUID]bool, []uuid.UUID, error) {
	participants, err := s.core.participants(authHeader, coursePhaseID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%w: could not load the participants: %w", ErrCore, err)
	}
	set := make(map[uuid.UUID]bool, len(participants))
	for id := range participants {
		set[id] = true
	}
	ids := sortedIDs(set)
	s.rememberParticipants(coursePhaseID, set, ids)
	return participants, set, ids, nil
}

// Save copies the draft of the phase's participants into allocations and waitlist, which later
// phases and tutors read. Students do not see it before Publish.
func (s *MatchingService) Save(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, actor matchingDTO.Actor) (matchingDTO.SaveResult, error) {
	participants, isParticipant, _, err := s.participantIDs(authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.SaveResult{}, err
	}

	var result matchingDTO.SaveResult
	err = s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, _ db.MatchingWorkspace) error {
		config, err := loadConfig(ctx, qtx, coursePhaseID)
		if err != nil {
			return err
		}
		rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		if err := qtx.DeleteAllocationsByPhase(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("could not clear the allocations: %w", err)
		}
		if err := qtx.DeleteWaitlistByPhase(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("could not clear the waitlist: %w", err)
		}
		for _, row := range rows {
			if !isParticipant[row.CourseParticipationID] || !row.TeamID.Valid {
				continue
			}
			participant := participants[row.CourseParticipationID]
			err := qtx.UpsertAllocationForParticipant(ctx, db.UpsertAllocationForParticipantParams{
				ID:                    uuid.New(),
				CourseParticipationID: row.CourseParticipationID,
				TeamID:                uuid.UUID(row.TeamID.Bytes),
				CoursePhaseID:         coursePhaseID,
				StudentFirstName:      participant.FirstName,
				StudentLastName:       participant.LastName,
			})
			if err != nil {
				return fmt.Errorf("could not save the allocation of %s: %w", row.CourseParticipationID, err)
			}
			result.Allocations++
		}
		for _, row := range participantWaitlist(rows, isParticipant) {
			if !config.WaitlistAllowed {
				break
			}
			err := qtx.InsertWaitlistEntry(ctx, db.InsertWaitlistEntryParams{
				CoursePhaseID:         coursePhaseID,
				CourseParticipationID: row.CourseParticipationID,
				Position:              row.WaitlistPosition.Int32,
				ManuallyMoved:         row.WaitlistManual,
			})
			if err != nil {
				return fmt.Errorf("could not save the waitlist entry of %s: %w", row.CourseParticipationID, err)
			}
			result.Waitlist++
		}
		workspace, err := qtx.MarkMatchingWorkspaceSaved(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not mark the workspace as saved: %w", err)
		}
		result.SavedVersion = workspace.SavedVersion.Int64
		result.LastSavedAt = workspace.LastSavedAt.Time
		return nil
	})
	if err != nil {
		return matchingDTO.SaveResult{}, err
	}
	s.hub.publish(coursePhaseID, "saved", map[string]any{
		"savedVersion": result.SavedVersion,
		"lastSavedAt":  result.LastSavedAt,
		"actor":        actor,
	})
	return result, nil
}

const (
	placementWaitlist = "waitlist"
	placementNone     = "none"
)

// placementKind is what a publish mail tells a student: their team id, waitlist or none. A new
// waitlist position alone does not change it, so moving up the waitlist sends no mail.
func placementKind(p place) string {
	switch {
	case p.inTeam():
		return p.team.String()
	case p.waitlisted():
		return placementWaitlist
	}
	return placementNone
}

func (s *MatchingService) PublishPreview(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (matchingDTO.PublishPreview, error) {
	participants, isParticipant, ids, err := s.participantIDs(authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishPreview{}, err
	}
	workspace, err := s.getWorkspaceRow(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishPreview{}, fmt.Errorf("could not load the workspace: %w", err)
	}
	rows, err := s.queries.GetMatchingDraft(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishPreview{}, fmt.Errorf("could not load the draft: %w", err)
	}
	saved, err := loadSaved(ctx, &s.queries, coursePhaseID, isParticipant)
	if err != nil {
		return matchingDTO.PublishPreview{}, fmt.Errorf("could not load the saved state: %w", err)
	}
	publishedRows, err := s.queries.GetPublishedPlacements(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishPreview{}, fmt.Errorf("could not load the published state: %w", err)
	}
	published := publishedPlaces(publishedRows)
	told, err := toldPlacements(ctx, &s.queries, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishPreview{}, err
	}

	preview := matchingDTO.PublishPreview{
		FirstPublish:     !workspace.Published,
		UnsavedChanges:   countChanged(draftPlaces(rows, isParticipant), saved, ids),
		Mails:            len(mailRecipients(ids, saved, told)),
		RemovedButPassed: []uuid.UUID{},
	}
	for _, id := range ids {
		next, previous := saved[id], published[id]
		switch {
		case next.inTeam() && !previous.inTeam():
			preview.NewlyPlaced++
		case next.inTeam() && previous.team != next.team:
			preview.ChangedTeam++
		case next.inTeam():
			preview.Unchanged++
		case next.waitlisted():
			preview.Waitlisted++
		case previous.placed():
			preview.Removed++
		default:
			preview.Unplaced++
		}
		if previous.inTeam() && !next.inTeam() && participants[id].PassStatus == passStatusPassed {
			preview.RemovedButPassed = append(preview.RemovedButPassed, id)
		}
	}
	return preview, nil
}

type publishMail struct {
	id       uuid.UUID
	template string
	place    place
}

// Publish makes the saved state visible to students, mails the students whose placement changed and
// passes the students placed in a team.
func (s *MatchingService) Publish(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, actor matchingDTO.Actor, sendMail bool) (matchingDTO.PublishResult, error) {
	participants, isParticipant, ids, err := s.participantIDs(authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishResult{}, err
	}
	config, err := s.GetConfig(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.PublishResult{}, err
	}

	var result matchingDTO.PublishResult
	var mails []publishMail
	var placed []uuid.UUID
	var waitlistTotal int
	publishID := uuid.New()
	err = s.inTx(ctx, coursePhaseID, func(qtx *db.Queries, workspace db.MatchingWorkspace) error {
		rows, err := qtx.GetMatchingDraft(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the draft: %w", err)
		}
		allocations, err := qtx.GetAllocationsByCoursePhase(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the saved allocations: %w", err)
		}
		waitlist, err := qtx.GetWaitlist(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not load the saved waitlist: %w", err)
		}
		waitlist = participantSavedWaitlist(waitlist, isParticipant)
		saved := savedPlaces(allocations, waitlist)
		if countChanged(draftPlaces(rows, isParticipant), saved, ids) > 0 {
			return ErrUnsavedChanges
		}
		if err := qtx.DeletePublishedPlacementsByPhase(ctx, coursePhaseID); err != nil {
			return fmt.Errorf("could not clear the published state: %w", err)
		}
		// Saved rows of students who left the phase since the save are not published.
		for _, allocation := range allocations {
			if !isParticipant[allocation.CourseParticipationID] {
				continue
			}
			placed = append(placed, allocation.CourseParticipationID)
			err := qtx.InsertPublishedPlacement(ctx, db.InsertPublishedPlacementParams{
				CoursePhaseID:         coursePhaseID,
				CourseParticipationID: allocation.CourseParticipationID,
				TeamID:                pgtype.UUID{Bytes: allocation.TeamID, Valid: true},
				StudentFirstName:      allocation.StudentFirstName,
				StudentLastName:       allocation.StudentLastName,
			})
			if err != nil {
				return fmt.Errorf("could not publish the placement of %s: %w", allocation.CourseParticipationID, err)
			}
		}
		for _, entry := range waitlist {
			participant, ok := participants[entry.CourseParticipationID]
			if !ok {
				continue
			}
			waitlistTotal++
			err := qtx.InsertPublishedPlacement(ctx, db.InsertPublishedPlacementParams{
				CoursePhaseID:         coursePhaseID,
				CourseParticipationID: entry.CourseParticipationID,
				WaitlistPosition:      pgtype.Int4{Int32: entry.Position, Valid: true},
				StudentFirstName:      participant.FirstName,
				StudentLastName:       participant.LastName,
			})
			if err != nil {
				return fmt.Errorf("could not publish the waitlist entry of %s: %w", entry.CourseParticipationID, err)
			}
		}
		updated, err := qtx.MarkMatchingWorkspacePublished(ctx, coursePhaseID)
		if err != nil {
			return fmt.Errorf("could not mark the workspace as published: %w", err)
		}
		result.PublishedAt = updated.LastPublishedAt.Time

		if !sendMail {
			return nil
		}
		told, err := toldPlacements(ctx, qtx, coursePhaseID)
		if err != nil {
			return err
		}
		mails = mailRecipients(ids, saved, told)
		if len(mails) == 0 {
			return nil
		}
		recipients := make([]uuid.UUID, 0, len(mails))
		placements := make([]string, 0, len(mails))
		for _, mail := range mails {
			recipients = append(recipients, mail.id)
			placements = append(placements, placementKind(mail.place))
		}
		if err := qtx.ClaimPublishMail(ctx, db.ClaimPublishMailParams{
			CoursePhaseID: coursePhaseID, CourseParticipationIds: recipients, PublishID: publishID, Placements: placements,
		}); err != nil {
			return fmt.Errorf("could not claim the publish mails: %w", err)
		}
		return nil
	})
	if err != nil {
		return matchingDTO.PublishResult{}, err
	}

	// The publish is committed, so a client that disconnects must not stop the mails halfway.
	ctx = context.WithoutCancel(ctx)
	if len(mails) > 0 {
		result.Mailed, result.MailFailures = s.sendPublishMails(ctx, authHeader, coursePhaseID, publishID, config, participants, mails, waitlistTotal)
	}
	result.Passed = s.passPlaced(ctx, authHeader, coursePhaseID, participants, placed)

	s.hub.publish(coursePhaseID, "published", map[string]any{"lastPublishedAt": result.PublishedAt, "actor": actor})
	return result, nil
}

// toldPlacements returns the placement kind each student was last told about by a kept mail.
func toldPlacements(ctx context.Context, q *db.Queries, coursePhaseID uuid.UUID) (map[uuid.UUID]string, error) {
	lastMails, err := q.GetLastPublishMails(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load earlier publish mails: %w", err)
	}
	told := make(map[uuid.UUID]string, len(lastMails))
	for _, mail := range lastMails {
		told[mail.CourseParticipationID] = mail.Placement
	}
	return told, nil
}

// mailRecipients picks who gets a mail: everyone whose published placement differs from what their
// last kept mail told them, where no mail counts as none. A mail that failed released its claim, so
// it is sent again. A student who was mailed before gets the change template.
func mailRecipients(ids []uuid.UUID, published map[uuid.UUID]place, told map[uuid.UUID]string) []publishMail {
	mails := make([]publishMail, 0)
	for _, id := range ids {
		next := published[id]
		last, mailedBefore := told[id]
		if !mailedBefore {
			last = placementNone
		}
		if placementKind(next) == last {
			continue
		}
		template := "publish"
		if mailedBefore {
			template = "change"
		}
		mails = append(mails, publishMail{id: id, template: template, place: next})
	}
	return mails
}

// sendPublishMails sends the mails through core, one request per template and placeholder values,
// because core takes one placeholder map per request. Claims of mails that surely failed are
// released, so the student counts as not mailed before. When the outcome is unknown the claims stay:
// a missing change mail is better than a second publish mail.
func (s *MatchingService) sendPublishMails(ctx context.Context, authHeader string, coursePhaseID, publishID uuid.UUID, config db.MatchingConfig, participants map[uuid.UUID]coreRequests.Participant, mails []publishMail, waitlistTotal int) (int, int) {
	phaseName, err := s.core.phaseName(ctx, authHeader, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not load the phase name for the publish mails")
	}
	teams, _, err := s.phaseTeams(ctx, &s.queries, coursePhaseID)
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not load the team names for the publish mails")
	}

	type group struct {
		template     string
		placeholders map[string]string
		ids          []uuid.UUID
	}
	groups := make(map[string]*group)
	keys := make([]string, 0)
	for _, mail := range mails {
		placeholders := mailPlaceholders(mail.place, teams, config.ShowWaitlistPosition, waitlistTotal)
		placeholders["coursePhaseName"] = phaseName
		key := mail.template + "|" + placeholders["teamName"] + "|" + placeholders["placement"]
		if groups[key] == nil {
			groups[key] = &group{template: mail.template, placeholders: placeholders}
			keys = append(keys, key)
		}
		groups[key].ids = append(groups[key].ids, mail.id)
	}

	idsByEmail := make(map[string]uuid.UUID, len(participants))
	for id, participant := range participants {
		idsByEmail[strings.ToLower(participant.Email)] = id
	}

	mailed, failures := 0, 0
	for _, key := range keys {
		g := groups[key]
		subject, content := config.PublishMailSubject, config.PublishMailContent
		if g.template == "change" {
			subject, content = config.ChangeMailSubject, config.ChangeMailContent
		}
		request := manualMailRequest{
			Subject:                         fillPlaceholders(subject, g.placeholders, false),
			Content:                         fillPlaceholders(content, g.placeholders, true),
			RecipientCourseParticipationIDs: g.ids,
		}
		report, err := s.core.sendManualMail(ctx, authHeader, coursePhaseID, request)
		if err != nil {
			log.WithError(err).WithField("coursePhaseID", coursePhaseID).Error("could not send publish mails")
			failures += len(g.ids)
			if errors.Is(err, errCoreRejected) {
				s.releaseClaims(ctx, coursePhaseID, publishID, g.ids)
			}
			continue
		}
		mailed += len(report.SuccessfulEmails)
		failed := make([]uuid.UUID, 0, len(report.FailedEmails))
		for _, email := range report.FailedEmails {
			if id, ok := idsByEmail[strings.ToLower(email)]; ok {
				failed = append(failed, id)
			}
		}
		failures += len(report.FailedEmails)
		s.releaseClaims(ctx, coursePhaseID, publishID, failed)
	}
	return mailed, failures
}

func (s *MatchingService) releaseClaims(ctx context.Context, coursePhaseID, publishID uuid.UUID, ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	err := s.queries.ReleasePublishMailClaims(ctx, db.ReleasePublishMailClaimsParams{
		CoursePhaseID: coursePhaseID, PublishID: publishID, CourseParticipationIds: ids,
	})
	if err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Warn("could not release publish mail claims")
	}
}

var placeholderPattern = regexp.MustCompile(`{{\s*([^{}]+)\s*}}`)

// fillPlaceholders puts this phase's values into a mail template and leaves core's own placeholders,
// such as {{firstName}}, for core. Core inserts values as they are, so the HTML content gets ours
// escaped, while the plain text subject does not.
func fillPlaceholders(template string, values map[string]string, escape bool) string {
	return placeholderPattern.ReplaceAllStringFunc(template, func(match string) string {
		value, ok := values[strings.TrimSpace(strings.Trim(match, "{}"))]
		if !ok {
			return match
		}
		if escape {
			return html.EscapeString(value)
		}
		return value
	})
}

func mailPlaceholders(p place, teams map[uuid.UUID]db.Team, showPosition bool, waitlistTotal int) map[string]string {
	placeholders := map[string]string{"teamName": "", "placement": "", "waitlistPosition": "", "waitlistTotal": ""}
	switch {
	case p.inTeam():
		name := teams[p.team].Name
		placeholders["teamName"] = name
		placeholders["placement"] = fmt.Sprintf("You are in team %s.", name)
	case p.waitlisted() && showPosition:
		placeholders["waitlistPosition"] = strconv.Itoa(int(p.waitlist))
		placeholders["waitlistTotal"] = strconv.Itoa(waitlistTotal)
		placeholders["placement"] = fmt.Sprintf("You are on the waitlist, position %d of %d.", p.waitlist, waitlistTotal)
	case p.waitlisted():
		placeholders["placement"] = "You are on the waitlist."
	default:
		placeholders["placement"] = "You are no longer placed in a team."
	}
	return placeholders
}

// passPlaced sets the pass status "passed" for every student placed in a team who has not passed
// yet. Publishing already happened, so a failure is logged and reported as zero passed.
func (s *MatchingService) passPlaced(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, participants map[uuid.UUID]coreRequests.Participant, placed []uuid.UUID) int {
	pending := make([]uuid.UUID, 0, len(placed))
	for _, id := range placed {
		if participant, ok := participants[id]; ok && participant.PassStatus != passStatusPassed {
			pending = append(pending, id)
		}
	}
	if err := s.core.setPassStatus(ctx, authHeader, coursePhaseID, pending, passStatusPassed); err != nil {
		log.WithError(err).WithField("coursePhaseID", coursePhaseID).Error("could not pass the placed students")
		return 0
	}
	return len(pending)
}

// GetWaitlist returns the saved waitlist of the phase's participants in position order.
func (s *MatchingService) GetWaitlist(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) ([]matchingDTO.WaitlistEntry, error) {
	_, isParticipant, _, err := s.participantIDs(authHeader, coursePhaseID)
	if err != nil {
		return nil, err
	}
	rows, err := s.queries.GetWaitlist(ctx, coursePhaseID)
	if err != nil {
		return nil, fmt.Errorf("could not load the saved waitlist: %w", err)
	}
	waitlist := participantSavedWaitlist(rows, isParticipant)
	entries := make([]matchingDTO.WaitlistEntry, 0, len(waitlist))
	for _, entry := range waitlist {
		entries = append(entries, matchingDTO.WaitlistEntry{
			CourseParticipationID: entry.CourseParticipationID,
			Position:              int(entry.Position),
			ManuallyMoved:         entry.ManuallyMoved,
		})
	}
	return entries, nil
}

// CloseWaitlist fails every participant still on the saved waitlist.
func (s *MatchingService) CloseWaitlist(ctx context.Context, authHeader string, coursePhaseID uuid.UUID) (matchingDTO.WaitlistCloseResult, error) {
	_, isParticipant, _, err := s.participantIDs(authHeader, coursePhaseID)
	if err != nil {
		return matchingDTO.WaitlistCloseResult{}, err
	}
	rows, err := s.queries.GetWaitlist(ctx, coursePhaseID)
	if err != nil {
		return matchingDTO.WaitlistCloseResult{}, fmt.Errorf("could not load the saved waitlist: %w", err)
	}
	// Core's pass status batch fails as a whole, so one student who left the phase would block it.
	waitlist := participantSavedWaitlist(rows, isParticipant)
	ids := make([]uuid.UUID, 0, len(waitlist))
	for _, entry := range waitlist {
		ids = append(ids, entry.CourseParticipationID)
	}
	if err := s.core.setPassStatus(ctx, authHeader, coursePhaseID, ids, passStatusFailed); err != nil {
		return matchingDTO.WaitlistCloseResult{}, fmt.Errorf("%w: could not fail the waitlisted students: %w", ErrCore, err)
	}
	return matchingDTO.WaitlistCloseResult{Failed: len(ids)}, nil
}
