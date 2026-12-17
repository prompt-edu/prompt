package matching

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/stretchr/testify/suite"
)

const testAuthHeader = "Bearer test"

var testActor = matchingDTO.Actor{UserID: "lecturer-1", Name: "Ada Lovelace"}

// MatchingServiceTestSuite shares one database; every test works in its own course phase.
type MatchingServiceTestSuite struct {
	suite.Suite
	ctx     context.Context
	cleanup func()
	conn    *pgxpool.Pool
	queries *db.Queries
	core    *fakeCore
	service *MatchingService
}

func (suite *MatchingServiceTestSuite) SetupSuite() {
	suite.ctx = context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(suite.ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	suite.Require().NoError(err)
	suite.cleanup = cleanup
	suite.conn = testDB.Conn
	suite.queries = testDB.Queries
	suite.core = newFakeCore(suite.T())
	suite.service = NewMatchingService(*testDB.Queries, testDB.Conn)
	suite.service.core = coreClient{baseURL: suite.core.server.URL}
}

func (suite *MatchingServiceTestSuite) TearDownSuite() {
	if suite.cleanup != nil {
		suite.cleanup()
	}
}

func (suite *MatchingServiceTestSuite) SetupTest() {
	suite.core.reset()
}

// phase is one course phase with teams and participants.
type phase struct {
	id       uuid.UUID
	teams    []uuid.UUID
	students []uuid.UUID
}

func (suite *MatchingServiceTestSuite) newPhase(teamCount, studentCount int) phase {
	p := phase{id: uuid.New()}
	participants := make([]fakeParticipant, 0, studentCount)
	for i := range teamCount {
		id := uuid.New()
		suite.Require().NoError(suite.queries.CreateTeam(suite.ctx, db.CreateTeamParams{
			ID: id, Name: string(rune('A' + i)), CoursePhaseID: p.id,
		}))
		p.teams = append(p.teams, id)
	}
	for i := range studentCount {
		id := uuid.New()
		p.students = append(p.students, id)
		participants = append(participants, fakeParticipant{
			id: id, firstName: "Student", lastName: string(rune('A' + i)), email: id.String() + "@example.com", passStatus: "not_assessed",
		})
	}
	suite.core.setParticipants(p.id, participants...)
	return p
}

func (suite *MatchingServiceTestSuite) exec(sql string, args ...any) {
	_, err := suite.conn.Exec(suite.ctx, sql, args...)
	suite.Require().NoError(err)
}

func (suite *MatchingServiceTestSuite) allowWaitlist(p phase) {
	_, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.exec(`UPDATE matching_config SET waitlist_allowed = TRUE WHERE course_phase_id = $1`, p.id)
}

func (suite *MatchingServiceTestSuite) ops(p phase, ops ...matchingDTO.Op) matchingDTO.OpsResponse {
	response, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, ops)
	suite.Require().NoError(err)
	return response
}

func (suite *MatchingServiceTestSuite) draft(p phase) map[uuid.UUID]db.MatchingDraft {
	rows, err := suite.queries.GetMatchingDraft(suite.ctx, p.id)
	suite.Require().NoError(err)
	result := make(map[uuid.UUID]db.MatchingDraft, len(rows))
	for _, row := range rows {
		result[row.CourseParticipationID] = row
	}
	return result
}

func move(teamID *uuid.UUID, ids ...uuid.UUID) matchingDTO.Op {
	return matchingDTO.Op{Type: "move", CourseParticipationIDs: ids, TeamID: teamID}
}

func waitlist(position *int, ids ...uuid.UUID) matchingDTO.Op {
	return matchingDTO.Op{Type: "waitlist", CourseParticipationIDs: ids, Position: position}
}

func teamOf(row db.MatchingDraft) uuid.UUID { return uuid.UUID(row.TeamID.Bytes) }

func TestMatchingServiceTestSuite(t *testing.T) {
	suite.Run(t, new(MatchingServiceTestSuite))
}

func (suite *MatchingServiceTestSuite) TestConfigDefaultsAreCreatedOnceWithAStableLotSeed() {
	p := suite.newPhase(0, 0)
	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.True(config.SurveyEnabled)
	suite.Equal(PreferenceAll, config.PreferenceMode)
	suite.EqualValues(3, config.TopK)
	suite.True(config.SkillsEnabled)
	suite.False(config.WaitlistAllowed)
	suite.Equal("level", config.SeatPriority)
	suite.Equal(levelSourceAssessment, config.LevelSource)
	suite.EqualValues(20, config.TimeLimitSeconds)

	again, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal(config.LotSeed, again.LotSeed)
}

func (suite *MatchingServiceTestSuite) TestUpdateConfigMarksMatchingChangesOnly() {
	p := suite.newPhase(0, 0)
	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	input := matchingDTO.MatchingConfigFromDB(config).MatchingConfigInput
	input.CardAttributes = nil

	input.PublishMail.Subject = "New subject"
	updated, err := suite.service.UpdateConfig(suite.ctx, p.id, testActor, input)
	suite.Require().NoError(err)
	suite.Equal([]string{}, updated.CardAttributes)
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.False(workspace.ConstraintsChangedAt.Valid, "a mail template does not change what a run proposes")

	input.PreferenceWeight = 10
	_, err = suite.service.UpdateConfig(suite.ctx, p.id, testActor, input)
	suite.Require().NoError(err)
	workspace, err = suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.True(workspace.ConstraintsChangedAt.Valid)

	input.TopK = 0
	_, err = suite.service.UpdateConfig(suite.ctx, p.id, testActor, input)
	suite.ErrorIs(err, ErrInvalidInput)
}

func (suite *MatchingServiceTestSuite) TestConstraintsRejectTeamsOfOtherPhasesAndUnknownSkills() {
	p := suite.newPhase(1, 0)
	other := suite.newPhase(1, 0)
	min := 1
	input := matchingDTO.ConstraintInput{
		TeamIDs: []uuid.UUID{other.teams[0]}, AttributeKey: "gender", Operator: "eq", Value: "female",
		Min: &min, Hard: true, Weight: 10, Origin: matchingDTO.OriginProject, Active: true,
	}
	_, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.ErrorIs(err, ErrInvalidInput)

	input.TeamIDs = []uuid.UUID{p.teams[0], p.teams[0]}
	created, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.Require().NoError(err)
	suite.Equal([]uuid.UUID{p.teams[0]}, created.TeamIDs)

	input.AttributeKey = SkillKeyPrefix + uuid.NewString()
	_, err = suite.service.UpdateConstraint(suite.ctx, testAuthHeader, p.id, created.ID, input)
	suite.ErrorIs(err, ErrInvalidInput)

	suite.Require().NoError(suite.service.DeleteConstraint(suite.ctx, p.id, created.ID))
	suite.ErrorIs(suite.service.DeleteConstraint(suite.ctx, p.id, created.ID), ErrNotFound)
}

func (suite *MatchingServiceTestSuite) TestCopiedAnswerKeysPairQuestionsByOrderTitleAndType() {
	source, target := uuid.New(), uuid.New()
	question := func(title, questionType string, order int32) exportedQuestion {
		return exportedQuestion{QuestionID: uuid.New(), Title: title, Type: questionType, OrderNum: order, Options: []string{}}
	}
	city, german, dropped := question("City", "text", 1), question("German", "multiselect", 2), question("Hobby", "text", 3)
	twinA, twinB := question("Comment", "text", 4), question("Comment", "text", 4)
	copiedCity, copiedGerman := question("City", "text", 1), question("German", "multiselect", 2)
	suite.core.setQuestions(source, city, german, dropped, twinA, twinB)
	suite.core.setQuestions(target, copiedGerman, copiedCity, question("Hobby", "multiselect", 3), question("Comment", "text", 4), question("Comment", "text", 4))

	keys, err := suite.service.CopiedAnswerKeys(testAuthHeader, source, target)
	suite.Require().NoError(err)
	suite.Equal(map[string]string{
		AnswerKeyPrefix + city.QuestionID.String():   AnswerKeyPrefix + copiedCity.QuestionID.String(),
		AnswerKeyPrefix + german.QuestionID.String(): AnswerKeyPrefix + copiedGerman.QuestionID.String(),
	}, keys, "a question of another type and two that look the same have no counterpart")

	_, err = suite.service.CopiedAnswerKeys(testAuthHeader, source, uuid.New())
	suite.Error(err, "core lists no questions for an unknown phase")
}

func (suite *MatchingServiceTestSuite) TestConstraintOnAQuestionNobodyAnsweredYet() {
	p := suite.newPhase(1, 0)
	questionID := uuid.New()
	min := 1
	input := matchingDTO.ConstraintInput{
		TeamIDs: []uuid.UUID{p.teams[0]}, AttributeKey: AnswerKeyPrefix + questionID.String(), Operator: "gte", Value: "4",
		Min: &min, Hard: true, Weight: 10, Origin: matchingDTO.OriginProject, Active: true,
	}
	_, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.ErrorIs(err, ErrInvalidInput, "core lists no such question")

	suite.core.setQuestions(p.id, exportedQuestion{QuestionID: questionID, Title: "German", Type: "multiselect", Options: []string{"A1/A2", "B1/B2", "C1/C2", "Native"}})
	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.Require().NoError(err)

	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	_, attributes, err := suite.service.loadStudents(suite.ctx, testAuthHeader, p.id, config)
	suite.Require().NoError(err)
	suite.Equal("German at least B1/B2", ruleLabel(attributes, input.AttributeKey, "gte", "4"))
}

func (suite *MatchingServiceTestSuite) TestAttributeKeyValidatorKnowsThePhaseSkills() {
	p := suite.newPhase(0, 0)
	skillID := uuid.New()
	suite.Require().NoError(suite.queries.CreateSkill(suite.ctx, db.CreateSkillParams{ID: skillID, Name: "Swift", CoursePhaseID: p.id}))
	check := suite.service.AttributeKeyValidator(suite.ctx, testAuthHeader, p.id)
	suite.NoError(check("gender"))
	suite.NoError(check(SkillKeyPrefix + skillID.String()))
	suite.ErrorIs(check(SkillKeyPrefix+uuid.NewString()), ErrInvalidInput)
	suite.ErrorIs(check("shoeSize"), ErrInvalidInput)
}

func (suite *MatchingServiceTestSuite) TestOpsMoveBumpsTheVersionAndNamesTheActor() {
	p := suite.newPhase(2, 3)
	response := suite.ops(p, move(&p.teams[0], p.students[0], p.students[1]))

	suite.EqualValues(1, response.Version)
	suite.Len(response.Placements, 2)
	for _, placement := range response.Placements {
		suite.Equal(p.teams[0], *placement.TeamID)
		suite.Equal("manual", *placement.ChangeSource)
		suite.Equal(testActor.Name, *placement.ChangedBy)
	}
	suite.Equal(2, response.UnsavedChanges)
	suite.Equal(0, response.UnpublishedChanges)

	response = suite.ops(p, move(&p.teams[1], p.students[0]))
	suite.EqualValues(2, response.Version)
	draft := suite.draft(p)
	suite.Equal(p.teams[1], teamOf(draft[p.students[0]]))
	suite.EqualValues(2, draft[p.students[0]].ChangedVersion)
	suite.EqualValues(1, draft[p.students[1]].ChangedVersion)
}

func (suite *MatchingServiceTestSuite) TestOpsWaitlistKeepsPositionsContiguous() {
	p := suite.newPhase(1, 4)
	s := p.students
	_, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{waitlist(nil, s[0])})
	suite.ErrorIs(err, ErrInvalidInput, "the waitlist needs to be allowed")

	suite.allowWaitlist(p)
	suite.ops(p, waitlist(nil, s[0], s[1]))
	first := 1
	response := suite.ops(p, waitlist(&first, s[2]))

	draft := suite.draft(p)
	suite.EqualValues(1, draft[s[2]].WaitlistPosition.Int32)
	suite.True(draft[s[2]].WaitlistManual)
	suite.EqualValues(2, draft[s[0]].WaitlistPosition.Int32)
	suite.EqualValues(3, draft[s[1]].WaitlistPosition.Int32)
	suite.False(draft[s[0]].WaitlistManual)
	suite.EqualValues(1, draft[s[0]].ChangedVersion, "moving down the waitlist is no change by hand")
	suite.Len(response.Placements, 3, "the shifted students come back too")

	suite.ops(p, move(&p.teams[0], s[2]))
	draft = suite.draft(p)
	suite.False(draft[s[2]].WaitlistPosition.Valid)
	suite.False(draft[s[2]].WaitlistManual)
	suite.EqualValues(1, draft[s[0]].WaitlistPosition.Int32)
	suite.EqualValues(2, draft[s[1]].WaitlistPosition.Int32)
}

func (suite *MatchingServiceTestSuite) TestOpsLockRules() {
	p := suite.newPhase(2, 2)
	s := p.students
	_, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{{Type: "lock", CourseParticipationIDs: s[:1], Locked: true}})
	suite.ErrorIs(err, ErrInvalidInput, "a student in the pool cannot be locked")

	suite.ops(p, move(&p.teams[0], s[0]), matchingDTO.Op{Type: "lock", CourseParticipationIDs: s[:1], Locked: true})
	suite.True(suite.draft(p)[s[0]].Locked)

	suite.ops(p, move(&p.teams[1], s[0]))
	suite.True(suite.draft(p)[s[0]].Locked, "a lock moves along to another team")

	suite.ops(p, move(nil, s[0]))
	row := suite.draft(p)[s[0]]
	suite.False(row.Locked, "the pool has no locks")
	suite.False(row.TeamID.Valid)
}

func (suite *MatchingServiceTestSuite) TestOpsExcludeMovesToThePoolAndReturnsTheRow() {
	p := suite.newPhase(2, 2)
	s := p.students
	suite.ops(p, move(&p.teams[0], s[0]))

	response := suite.ops(p, matchingDTO.Op{Type: "exclude", CourseParticipationID: s[0], TeamID: &p.teams[0], Excluded: true})
	suite.Require().Len(response.Placements, 1)
	suite.Nil(response.Placements[0].TeamID)
	suite.Equal([]matchingDTO.Exclusion{{CourseParticipationID: s[0], TeamID: p.teams[0]}}, response.Exclusions)

	_, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{move(&p.teams[0], s[0])})
	suite.ErrorIs(err, ErrInvalidInput)

	// An exclusion alone creates the draft row, so the client can always replace the student.
	response = suite.ops(p, matchingDTO.Op{Type: "exclude", CourseParticipationID: s[1], TeamID: &p.teams[1], Excluded: true})
	suite.Require().Len(response.Placements, 1)
	suite.Equal(s[1], response.Placements[0].CourseParticipationID)
	suite.Len(response.Exclusions, 1)

	response = suite.ops(p, matchingDTO.Op{Type: "exclude", CourseParticipationID: s[0], TeamID: &p.teams[0], Excluded: false})
	suite.Empty(response.Exclusions, "the full list of the student's exclusions comes back, now empty")
}

func (suite *MatchingServiceTestSuite) TestOpsRollBackAsAWhole() {
	p := suite.newPhase(1, 2)
	_, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{
		move(&p.teams[0], p.students[0]),
		{Type: "lock", CourseParticipationIDs: p.students[1:], Locked: true},
	})
	suite.ErrorIs(err, ErrInvalidInput)
	suite.Empty(suite.draft(p))
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.EqualValues(0, workspace.Version)
}

func (suite *MatchingServiceTestSuite) TestOpsRefuseStudentsOutsideThePhase() {
	p := suite.newPhase(1, 1)
	stranger := uuid.New()
	_, err := suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{move(&p.teams[0], p.students[0], stranger)})
	suite.ErrorIs(err, ErrInvalidInput)
	_, err = suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{
		{Type: "exclude", CourseParticipationID: stranger, TeamID: &p.teams[0], Excluded: true},
	})
	suite.ErrorIs(err, ErrInvalidInput)
	_, err = suite.service.ApplyOps(suite.ctx, testAuthHeader, p.id, testActor, []matchingDTO.Op{move(&p.teams[0], uuid.Nil)})
	suite.ErrorContains(err, "must not contain an empty id")

	suite.Empty(suite.draft(p))
	exclusions, err := suite.queries.GetMatchingExclusions(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Empty(exclusions)
}

func (suite *MatchingServiceTestSuite) TestOpsAskCoreAgainForAStudentMissingFromTheCache() {
	p := suite.newPhase(1, 2)
	// The cache is from before the second student joined.
	suite.service.rememberParticipants(p.id, map[uuid.UUID]bool{p.students[0]: true}, p.students[:1])

	response := suite.ops(p, move(&p.teams[0], p.students[1]))
	suite.Equal(1, response.UnsavedChanges, "the counts use the fresh participants too")
}

func (suite *MatchingServiceTestSuite) TestOpsResetUnlockedAndSaved() {
	p := suite.newPhase(2, 3)
	s := p.students
	suite.ops(p,
		move(&p.teams[0], s[0], s[1]),
		matchingDTO.Op{Type: "lock", CourseParticipationIDs: s[:1], Locked: true},
		move(&p.teams[1], s[2]),
	)
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)

	suite.ops(p, matchingDTO.Op{Type: "reset", Scope: "unlocked"})
	draft := suite.draft(p)
	suite.Equal(p.teams[0], teamOf(draft[s[0]]), "locked students stay")
	suite.False(draft[s[1]].TeamID.Valid)
	suite.False(draft[s[2]].TeamID.Valid)

	suite.ops(p, move(&p.teams[1], s[0]))
	response := suite.ops(p, matchingDTO.Op{Type: "reset", Scope: "saved"})
	suite.Equal(0, response.UnsavedChanges)
	draft = suite.draft(p)
	suite.Equal(p.teams[0], teamOf(draft[s[0]]))
	suite.False(draft[s[0]].Locked, "the lock was in another team than the saved one")
	suite.Equal(p.teams[0], teamOf(draft[s[1]]))
	suite.Equal(p.teams[1], teamOf(draft[s[2]]))
}

func (suite *MatchingServiceTestSuite) TestTurningTheWaitlistOffPoolsTheDraftWaitlist() {
	p := suite.newPhase(1, 3)
	s := p.students
	suite.allowWaitlist(p)
	suite.ops(p, move(&p.teams[0], s[0]), waitlist(nil, s[1], s[2]))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	_, events, unsubscribe := suite.service.hub.subscribe(p.id, testActor)
	defer unsubscribe()
	<-events // presence

	config, err := suite.service.GetConfig(suite.ctx, p.id)
	suite.Require().NoError(err)
	input := matchingDTO.MatchingConfigFromDB(config).MatchingConfigInput
	input.WaitlistAllowed = false
	other := matchingDTO.Actor{UserID: "lecturer-2", Name: "Grace Hopper"}
	_, err = suite.service.UpdateConfig(suite.ctx, p.id, other, input)
	suite.Require().NoError(err)

	draft := suite.draft(p)
	for _, id := range s[1:] {
		suite.False(draft[id].WaitlistPosition.Valid)
		suite.False(draft[id].TeamID.Valid)
		suite.Equal("manual", draft[id].ChangeSource.String)
		suite.Equal(other.Name, draft[id].ChangedBy.String)
	}
	suite.Equal(p.teams[0], teamOf(draft[s[0]]))
	saved, err := suite.queries.GetWaitlist(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Len(saved, 2, "the saved waitlist stays until the next save")

	event := <-events
	suite.Equal("workspace", event.name)
	suite.EqualValues(map[string]any{"version": int64(2), "reason": "config"}, event.data)
	workspace, err := suite.service.GetWorkspace(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(2, workspace.UnsavedChanges)
}

func (suite *MatchingServiceTestSuite) TestSaveWritesOnlyParticipantsAndRenumbersTheWaitlist() {
	p := suite.newPhase(1, 3)
	s := p.students
	ghost := uuid.New()
	suite.allowWaitlist(p)
	// Ops refuse students outside the phase, so the one who left is put on the waitlist directly.
	suite.exec(`INSERT INTO matching_draft (course_phase_id, course_participation_id, waitlist_position) VALUES ($1, $2, 1)`, p.id, ghost)
	suite.ops(p, move(&p.teams[0], s[0]), waitlist(nil, s[1]))

	result, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.Equal(1, result.Allocations)
	suite.Equal(1, result.Waitlist)
	suite.EqualValues(1, result.SavedVersion)

	allocations, err := suite.queries.GetAllocationsByCoursePhase(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Require().Len(allocations, 1)
	suite.Equal("Student", allocations[0].StudentFirstName)
	suite.Equal("A", allocations[0].StudentLastName)
	saved, err := suite.queries.GetWaitlist(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal([]db.Waitlist{{CoursePhaseID: p.id, CourseParticipationID: s[1], Position: 1}}, saved)

	workspace, err := suite.service.GetWorkspace(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(0, workspace.UnsavedChanges, "the student who left the phase does not count")
	suite.Equal(2, workspace.UnpublishedChanges)
	suite.Len(workspace.Placements, 2)
	suite.Len(workspace.Students, 3)
}

func (suite *MatchingServiceTestSuite) TestPublishMailsChangesWithTheRightTemplateOnce() {
	p := suite.newPhase(2, 4)
	s := p.students
	suite.allowWaitlist(p)
	suite.ops(p, move(&p.teams[0], s[0]), move(&p.teams[1], s[1]), waitlist(nil, s[2]))

	_, err := suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.ErrorIs(err, ErrUnsavedChanges)
	_, err = suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)

	result, err := suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Equal(3, result.Mailed)
	suite.Equal(2, result.Passed)
	mails := suite.core.recordedMails()
	suite.Len(mails, 3, "one request per team and one for the waitlist")
	for _, mail := range mails {
		suite.Equal("The teams for Team Phase are ready", mail.Subject)
		suite.Contains(mail.Content, "{{firstName}}", "core fills its own placeholders")
		suite.Contains(mail.Content, "The teams for Team Phase in {{courseName}} are ready.")
		if slices.Contains(mail.RecipientCourseParticipationIDs, s[2]) {
			suite.Contains(mail.Content, "You are on the waitlist, position 1 of 1.")
		}
	}
	passed := suite.core.recordedPassStatus()
	suite.Len(passed, 2)
	suite.Equal(passStatusPassed, passed[0].PassStatus)

	// s1 changes team and s3 is placed for the first time; s0 and the waitlist stay.
	suite.core.reset()
	suite.ops(p, move(&p.teams[0], s[1], s[3]))
	_, err = suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	preview, err := suite.service.PublishPreview(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.False(preview.FirstPublish)
	suite.Equal(1, preview.ChangedTeam)
	suite.Equal(1, preview.NewlyPlaced)
	suite.Equal(1, preview.Unchanged)
	suite.Equal(1, preview.Waitlisted)
	suite.Equal(2, preview.Mails, "s1 and s3 would get a mail")

	suite.core.failingEmails[s[3].String()+"@example.com"] = true
	result, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Equal(1, result.Mailed)
	suite.Equal(1, result.MailFailures)
	mails = suite.core.recordedMails()
	suite.Require().Len(mails, 2)
	for _, mail := range mails {
		if slices.Contains(mail.RecipientCourseParticipationIDs, s[1]) {
			suite.Equal("An update on the teams for Team Phase", mail.Subject, "s1 got a mail before")
		} else {
			suite.Equal([]uuid.UUID{s[3]}, mail.RecipientCourseParticipationIDs)
			suite.Equal("The teams for Team Phase are ready", mail.Subject)
		}
	}
	suite.NotContains(suite.toldPlacements(p), s[3], "the failed mail's claim is released")
	preview, err = suite.service.PublishPreview(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(1, preview.Mails, "the failed mail is still to send")

	suite.core.reset()
	_, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Len(suite.core.recordedMails(), 1, "only the failed mail is sent again")

	suite.core.reset()
	_, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Empty(suite.core.recordedMails(), "publishing the same state again mails nobody")
}

func (suite *MatchingServiceTestSuite) toldPlacements(p phase) map[uuid.UUID]string {
	rows, err := suite.queries.GetLastPublishMails(suite.ctx, p.id)
	suite.Require().NoError(err)
	told := make(map[uuid.UUID]string, len(rows))
	for _, row := range rows {
		told[row.CourseParticipationID] = row.Placement
	}
	return told
}

func (suite *MatchingServiceTestSuite) TestFailedPublishMailsAreSentByTheNextPublish() {
	p := suite.newPhase(1, 3)
	s := p.students
	suite.ops(p, move(&p.teams[0], s...))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)

	suite.core.failingEmails[s[0].String()+"@example.com"] = true
	suite.core.failingEmails[s[2].String()+"@example.com"] = true
	result, err := suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Equal(1, result.Mailed)
	suite.Equal(2, result.MailFailures)
	suite.Equal(map[uuid.UUID]string{s[1]: p.teams[0].String()}, suite.toldPlacements(p))

	suite.core.reset()
	result, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, true)
	suite.Require().NoError(err)
	suite.Equal(2, result.Mailed)
	mails := suite.core.recordedMails()
	suite.Require().Len(mails, 1)
	suite.ElementsMatch([]uuid.UUID{s[0], s[2]}, mails[0].RecipientCourseParticipationIDs)
	suite.Equal("The teams for Team Phase are ready", mails[0].Subject, "they never got the first mail")
	suite.Len(suite.toldPlacements(p), 3)
}

func (suite *MatchingServiceTestSuite) TestPublishSkipsStudentsWhoLeftThePhase() {
	p := suite.newPhase(1, 1)
	ghost := uuid.New()
	suite.ops(p, move(&p.teams[0], p.students[0]))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.exec(`INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id) VALUES ($1, $2, $3, $4)`,
		uuid.New(), ghost, p.teams[0], p.id)
	suite.exec(`INSERT INTO waitlist (course_phase_id, course_participation_id, position) VALUES ($1, $2, 1)`, p.id, uuid.New())

	result, err := suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, false)
	suite.Require().NoError(err)
	suite.Equal(1, result.Passed)
	published, err := suite.queries.GetPublishedPlacements(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Require().Len(published, 1)
	suite.Equal(p.students[0], published[0].CourseParticipationID)
}

func (suite *MatchingServiceTestSuite) TestNoWaitlistIsSavedOrAppliedWhileItIsOff() {
	p := suite.newPhase(1, 2)
	s := p.students
	// A draft waitlist left over from before the waitlist was turned off.
	suite.exec(`INSERT INTO matching_draft (course_phase_id, course_participation_id, waitlist_position) VALUES ($1, $2, 1)`, p.id, s[0])
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	saved, err := suite.queries.GetWaitlist(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Empty(saved)

	runID := suite.finishedRun(p, 0, []matchingDTO.Placement{
		{CourseParticipationID: s[0], TeamID: &p.teams[0]},
		{CourseParticipationID: s[1], WaitlistPosition: new(1)},
	})
	_, err = suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID})
	suite.Require().NoError(err)
	draft := suite.draft(p)
	suite.Equal(p.teams[0], teamOf(draft[s[0]]))
	suite.False(draft[s[1]].WaitlistPosition.Valid, "the proposal's waitlist goes to the pool")
}

func (suite *MatchingServiceTestSuite) TestPublishPreviewFlagsRemovedStudentsWhoPassed() {
	p := suite.newPhase(1, 2)
	s := p.students
	suite.ops(p, move(&p.teams[0], s[0], s[1]))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	_, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, false)
	suite.Require().NoError(err)
	suite.Empty(suite.core.recordedMails())

	suite.core.setParticipants(p.id,
		fakeParticipant{id: s[0], email: "a@example.com", passStatus: passStatusPassed},
		fakeParticipant{id: s[1], email: "b@example.com", passStatus: passStatusPassed})
	suite.ops(p, move(nil, s[1]))
	_, err = suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	preview, err := suite.service.PublishPreview(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(1, preview.Removed)
	suite.Equal([]uuid.UUID{s[1]}, preview.RemovedButPassed)
}

func (suite *MatchingServiceTestSuite) TestGetWaitlistReturnsTheSavedWaitlistOfParticipants() {
	p := suite.newPhase(1, 3)
	s := p.students
	empty, err := suite.service.GetWaitlist(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.NotNil(empty)
	suite.Empty(empty)

	first := 1
	suite.allowWaitlist(p)
	suite.ops(p, waitlist(nil, s[0], s[1], s[2]), waitlist(&first, s[2]))
	_, err = suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.core.setParticipants(p.id,
		fakeParticipant{id: s[1], email: "b@example.com"},
		fakeParticipant{id: s[2], email: "c@example.com"})

	entries, err := suite.service.GetWaitlist(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal([]matchingDTO.WaitlistEntry{
		{CourseParticipationID: s[2], Position: 1, ManuallyMoved: true},
		{CourseParticipationID: s[1], Position: 2},
	}, entries, "the student who left the phase is not listed and leaves no gap")
	workspace, err := suite.service.GetWorkspace(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(0, workspace.UnsavedChanges, "the closed gap is no unsaved change")
}

func (suite *MatchingServiceTestSuite) TestCloseWaitlistOnlyFailsCurrentParticipants() {
	p := suite.newPhase(1, 2)
	s := p.students
	suite.allowWaitlist(p)
	suite.ops(p, waitlist(nil, s...))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.core.setParticipants(p.id, fakeParticipant{id: s[1], email: "b@example.com"})

	result, err := suite.service.CloseWaitlist(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(1, result.Failed)
	updates := suite.core.recordedPassStatus()
	suite.Require().Len(updates, 1)
	suite.Equal(s[1], updates[0].CourseParticipationID)
}

func (suite *MatchingServiceTestSuite) TestPublishedWaitlistPositionsCloseTheGapsOfLeavers() {
	p := suite.newPhase(1, 3)
	s := p.students
	suite.allowWaitlist(p)
	suite.ops(p, waitlist(nil, s...))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.core.setParticipants(p.id,
		fakeParticipant{id: s[1], email: "b@example.com"},
		fakeParticipant{id: s[2], email: "c@example.com"})

	_, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, false)
	suite.Require().NoError(err)
	placement, err := suite.service.GetMyPlacement(suite.ctx, p.id, s[2])
	suite.Require().NoError(err)
	suite.Equal("waitlist", placement.Status)
	suite.Equal(2, *placement.WaitlistPosition)
	suite.Equal(2, *placement.WaitlistTotal)
}

func (suite *MatchingServiceTestSuite) TestCloseWaitlistFailsTheSavedWaitlist() {
	p := suite.newPhase(1, 2)
	suite.allowWaitlist(p)
	suite.ops(p, waitlist(nil, p.students...))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)

	result, err := suite.service.CloseWaitlist(suite.ctx, testAuthHeader, p.id)
	suite.Require().NoError(err)
	suite.Equal(2, result.Failed)
	for _, update := range suite.core.recordedPassStatus() {
		suite.Equal(passStatusFailed, update.PassStatus)
	}
}

func (suite *MatchingServiceTestSuite) TestMyPlacementOnlyShowsThePublishedState() {
	p := suite.newPhase(1, 3)
	s := p.students
	suite.allowWaitlist(p)
	suite.ops(p, move(&p.teams[0], s[0], s[1]), waitlist(nil, s[2]))
	_, err := suite.service.Save(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)

	before, err := suite.service.GetMyPlacement(suite.ctx, p.id, s[0])
	suite.Require().NoError(err)
	suite.False(before.Published)
	suite.Equal("none", before.Status)
	suite.Nil(before.Team)

	_, err = suite.service.Publish(suite.ctx, testAuthHeader, p.id, testActor, false)
	suite.Require().NoError(err)
	after, err := suite.service.GetMyPlacement(suite.ctx, p.id, s[0])
	suite.Require().NoError(err)
	suite.Equal("team", after.Status)
	suite.Require().NotNil(after.Team)
	suite.Len(after.Team.Members, 2)

	waiting, err := suite.service.GetMyPlacement(suite.ctx, p.id, s[2])
	suite.Require().NoError(err)
	suite.Equal("waitlist", waiting.Status)
	suite.Equal(1, *waiting.WaitlistPosition)
	suite.Equal(1, *waiting.WaitlistTotal)

	suite.exec(`UPDATE matching_config SET show_waitlist_position = FALSE WHERE course_phase_id = $1`, p.id)
	hidden, err := suite.service.GetMyPlacement(suite.ctx, p.id, s[2])
	suite.Require().NoError(err)
	suite.Nil(hidden.WaitlistPosition)
	suite.Nil(hidden.WaitlistTotal)
}

// finishedRun puts a done run with the given proposal into the registry, as if it had started at
// startVersion.
func (suite *MatchingServiceTestSuite) finishedRun(p phase, startVersion int64, proposal []matchingDTO.Placement) uuid.UUID {
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	problem := engine.Problem{SeatPriority: engine.SeatPriorityLevel}
	for _, id := range p.students {
		problem.Students = append(problem.Students, engine.Student{ID: id})
	}
	for _, id := range p.teams {
		problem.Teams = append(problem.Teams, engine.Team{ID: id})
	}
	run := &matchingRun{
		status: matchingDTO.RunStatus{
			ID: uuid.New(), State: matchingDTO.RunDone, StartedAt: time.Now(), StartVersion: startVersion, Proposal: proposal,
		},
		problem:              problem,
		cancel:               func() {},
		constraintsChangedAt: workspace.ConstraintsChangedAt,
	}
	suite.service.runs.runs[p.id] = run
	return run.status.ID
}

func (suite *MatchingServiceTestSuite) TestApplyRunKeepsManualChangesSinceTheStart() {
	p := suite.newPhase(2, 3)
	s := p.students
	suite.ops(p, move(&p.teams[0], s[0], s[1]))
	runID := suite.finishedRun(p, 1, []matchingDTO.Placement{
		{CourseParticipationID: s[0], TeamID: &p.teams[1]},
		{CourseParticipationID: s[1], TeamID: &p.teams[1]},
		{CourseParticipationID: s[2], TeamID: &p.teams[0]},
	})
	// A lecturer moves s1 after the run started: that decision wins over the proposal.
	suite.ops(p, move(nil, s[1]))

	result, err := suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID})
	suite.Require().NoError(err)
	suite.Equal([]uuid.UUID{s[1]}, result.Kept)
	suite.Equal(2, result.Stats.Assigned)
	suite.Equal(1, result.Stats.Unassigned)

	draft := suite.draft(p)
	suite.Equal(p.teams[1], teamOf(draft[s[0]]))
	suite.Equal("run", draft[s[0]].ChangeSource.String)
	suite.False(draft[s[0]].ChangedBy.Valid)
	suite.False(draft[s[1]].TeamID.Valid)
	suite.Equal("manual", draft[s[1]].ChangeSource.String)
	suite.Equal(p.teams[0], teamOf(draft[s[2]]))

	status, err := suite.service.GetRun(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.RunApplied, status.State)
	suite.Empty(suite.service.runs.runs[p.id].problem.Students, "an applied run lets go of the students' attributes")
	_, err = suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID})
	suite.ErrorIs(err, ErrRunNotDone)
}

func (suite *MatchingServiceTestSuite) TestApplyRunRefusesAStaleProposalUnlessForced() {
	p := suite.newPhase(1, 1)
	runID := suite.finishedRun(p, 0, []matchingDTO.Placement{{CourseParticipationID: p.students[0], TeamID: &p.teams[0]}})
	suite.Require().NoError(suite.service.TeamsChanged(suite.ctx, p.id, true))

	status, err := suite.service.GetRun(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.True(status.Stale)
	_, err = suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID})
	suite.ErrorIs(err, ErrStale)
	_, err = suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID, Force: true})
	suite.NoError(err)
}

func (suite *MatchingServiceTestSuite) TestRunSolvesTheDraftInTheBackground() {
	p := suite.newPhase(2, 4)
	suite.exec(`INSERT INTO matching_config (course_phase_id, time_limit_seconds) VALUES ($1, 1)`, p.id)
	suite.ops(p, move(&p.teams[0], p.students[0]), matchingDTO.Op{Type: "lock", CourseParticipationIDs: p.students[:1], Locked: true})

	started, err := suite.service.StartRun(suite.ctx, testAuthHeader, p.id, testActor)
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.RunRunning, started.State)
	suite.EqualValues(1, started.StartVersion)

	var status *matchingDTO.RunStatus
	suite.Eventually(func() bool {
		status, err = suite.service.GetRun(suite.ctx, p.id)
		return err == nil && status.State != matchingDTO.RunRunning
	}, 30*time.Second, 50*time.Millisecond)
	suite.Require().Equal(matchingDTO.RunDone, status.State, "error: %v", status.Error)
	suite.Len(status.Proposal, 4)
	for _, placement := range status.Proposal {
		suite.NotNil(placement.TeamID, "without a waitlist and size limits everyone gets a team")
		if placement.CourseParticipationID == p.students[0] {
			suite.Equal(p.teams[0], *placement.TeamID, "a lock holds")
			suite.True(placement.Locked)
		}
	}
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.True(workspace.LastRunAt.Valid)

	_, err = suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: status.ID})
	suite.Require().NoError(err)
	draft := suite.draft(p)
	suite.Len(draft, 4)
	suite.True(draft[p.students[0]].Locked)
}

func (suite *MatchingServiceTestSuite) TestADiscardedRunStaysCancelledWhenTheEngineFinishes() {
	p := suite.newPhase(1, 2)
	suite.finishedRun(p, 0, nil)
	run := suite.service.runs.runs[p.id]
	run.status.State = matchingDTO.RunCancelled
	ctx, cancel := context.WithCancel(suite.ctx)
	run.cancel = cancel

	// The engine is fast enough here to return a full result: the discard still wins.
	suite.service.solve(ctx, p.id, run)
	status, err := suite.service.GetRun(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.RunCancelled, status.State)
	suite.Nil(status.Proposal)
	suite.Nil(status.Stats)
	suite.Empty(run.problem.Students, "a cancelled run lets go of the students' attributes")
}

func (suite *MatchingServiceTestSuite) TestAProposalIsAppliedOnlyOnce() {
	p := suite.newPhase(1, 1)
	runID := suite.finishedRun(p, 0, []matchingDTO.Placement{{CourseParticipationID: p.students[0], TeamID: &p.teams[0]}})

	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := suite.service.ApplyRun(suite.ctx, p.id, testActor, matchingDTO.ApplyRunRequest{RunID: runID})
			errs <- err
		}()
	}
	first, second := <-errs, <-errs
	suite.ElementsMatch([]bool{true, false}, []bool{first == nil, second == nil}, "one apply wins: %v, %v", first, second)
	suite.True(errors.Is(first, ErrRunNotDone) || errors.Is(second, ErrRunNotDone))
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.EqualValues(1, workspace.Version, "the draft changed once")
}

func (suite *MatchingServiceTestSuite) TestDiscardRun() {
	p := suite.newPhase(1, 1)
	_, err := suite.service.DiscardRun(p.id)
	suite.ErrorIs(err, ErrNotFound)

	suite.finishedRun(p, 0, []matchingDTO.Placement{})
	status, err := suite.service.DiscardRun(p.id)
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.RunDiscarded, status.State)
	suite.Nil(status.Proposal)
	suite.Empty(suite.service.runs.runs[p.id].problem.Students, "a discarded run lets go of the students' attributes")

	suite.finishedRun(p, 0, nil)
	suite.service.runs.runs[p.id].status.State = matchingDTO.RunFailed
	status, err = suite.service.DiscardRun(p.id)
	suite.Require().NoError(err)
	suite.Equal(matchingDTO.RunDiscarded, status.State, "a failed run is dismissed for every editor")
	suite.Empty(suite.service.runs.runs[p.id].problem.Students)
}

func (suite *MatchingServiceTestSuite) TestForgetPhaseDropsOnlyThatPhasesRun() {
	deleted, kept := suite.newPhase(1, 1), suite.newPhase(1, 1)
	suite.finishedRun(deleted, 0, nil)
	suite.finishedRun(kept, 0, nil)
	run := suite.service.runs.runs[deleted.id]
	run.status.State = matchingDTO.RunRunning
	cancelled := false
	run.cancel = func() { cancelled = true }

	suite.service.ForgetPhase(deleted.id)
	suite.NotContains(suite.service.runs.runs, deleted.id)
	suite.True(cancelled, "a running run is cancelled")
	suite.Equal(matchingDTO.RunCancelled, run.status.State, "so a late engine result never becomes a proposal")
	suite.Contains(suite.service.runs.runs, kept.id)

	suite.service.ForgetPhase(uuid.New())
}

func (suite *MatchingServiceTestSuite) TestForgetStudentsDropsEveryRunHoldingThem() {
	inProblem, inProposal, other := suite.newPhase(1, 1), suite.newPhase(1, 1), suite.newPhase(1, 1)
	suite.finishedRun(inProblem, 0, nil)
	// An applied run has let go of its problem but still names the students in its proposal.
	suite.finishedRun(inProposal, 0, []matchingDTO.Placement{{CourseParticipationID: inProposal.students[0]}})
	suite.service.runs.runs[inProposal.id].problem = engine.Problem{}
	suite.finishedRun(other, 0, []matchingDTO.Placement{{CourseParticipationID: other.students[0]}})

	suite.service.ForgetStudents([]uuid.UUID{inProblem.students[0], inProposal.students[0]})
	suite.NotContains(suite.service.runs.runs, inProblem.id)
	suite.NotContains(suite.service.runs.runs, inProposal.id)
	suite.Contains(suite.service.runs.runs, other.id)
}

func (suite *MatchingServiceTestSuite) TestStartRunFailsWithoutCore() {
	p := suite.newPhase(1, 1)
	service := NewMatchingService(*suite.queries, suite.conn)
	service.core = coreClient{baseURL: "http://127.0.0.1:1"}
	_, err := service.StartRun(suite.ctx, testAuthHeader, p.id, testActor)
	suite.True(errors.Is(err, ErrCore))
}

func (suite *MatchingServiceTestSuite) TestTeamsChangedMakesProposalsStale() {
	p := suite.newPhase(1, 0)
	suite.Require().NoError(suite.service.TeamsChanged(suite.ctx, p.id, false))
	workspace, err := suite.service.getWorkspaceRow(suite.ctx, p.id)
	suite.Require().NoError(err)
	suite.Equal(pgtype.Timestamptz{}, workspace.ConstraintsChangedAt, "a rename changes nothing for a run")
}

func (suite *MatchingServiceTestSuite) TestConstraintsPerPhaseAreLimited() {
	p := suite.newPhase(1, 0)
	min := 1
	input := matchingDTO.ConstraintInput{
		TeamIDs: []uuid.UUID{p.teams[0]}, AttributeKey: "gender", Operator: "eq", Value: "female",
		Min: &min, Hard: true, Weight: 10, Origin: matchingDTO.OriginProject, Active: true,
	}
	_, err := suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.Require().NoError(err)
	suite.exec(`INSERT INTO matching_constraint (id, course_phase_id, team_ids, attribute_key, operator, attribute_value, min_count, hard, weight, origin, source, active)
		SELECT gen_random_uuid(), $1, ARRAY[$2::uuid], 'gender', 'eq', 'male', 1, TRUE, 10, 'project', 'manual', TRUE FROM generate_series(1, $3::int)`,
		p.id, p.teams[0], MaxConstraintsPerPhase-1)

	_, err = suite.service.CreateConstraint(suite.ctx, testAuthHeader, p.id, input)
	suite.ErrorIs(err, ErrInvalidInput)
	suite.Contains(err.Error(), "at most 1000 constraints")
}

func (suite *MatchingServiceTestSuite) TestStartRunRefusesMoreTeamsThanTheLimit() {
	p := suite.newPhase(MaxTeamsPerPhase+1, 1)
	_, err := suite.service.StartRun(suite.ctx, testAuthHeader, p.id, testActor)
	suite.ErrorIs(err, ErrInvalidInput)
	suite.Contains(err.Error(), "at most 500 teams")
	suite.Nil(suite.service.runs.runs[p.id], "no run starts")
}
