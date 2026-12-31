package actionItem

import (
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prompt-edu/prompt/servers/assessment/assessments/actionItem/actionItemDTO"
	db "github.com/prompt-edu/prompt/servers/assessment/db/sqlc"
)

func TestEarlierPhaseIDs(t *testing.T) {
	application, midterm, final, certificate, offGraph := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	phases := []sequencedCoursePhase{
		{ID: application, SequenceOrder: 1},
		{ID: midterm, SequenceOrder: 2},
		{ID: final, SequenceOrder: 3},
		{ID: certificate, SequenceOrder: 4},
		{ID: offGraph, SequenceOrder: -1},
	}

	assert.Equal(t, []uuid.UUID{midterm, application}, earlierPhaseIDs(phases, final))
	assert.Empty(t, earlierPhaseIDs(phases, application))
	assert.Empty(t, earlierPhaseIDs(phases, offGraph))
	assert.Empty(t, earlierPhaseIDs(phases, uuid.New()))
}

func startFakeCore(t *testing.T, orderedPhases ...uuid.UUID) {
	courseID := uuid.New()
	phases := make([]sequencedCoursePhase, 0, len(orderedPhases))
	for i, phaseID := range orderedPhases {
		phases = append(phases, sequencedCoursePhase{ID: phaseID, SequenceOrder: i + 1})
	}

	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/api/course_phases/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"courseID": courseID})
			return
		}
		if r.URL.Path == "/api/courses/"+courseID.String() {
			_ = json.NewEncoder(w).Encode(map[string]any{"coursePhases": phases})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(core.Close)
	t.Setenv("SERVER_CORE_HOST", core.URL)
}

func seedAssessment(t *testing.T, queries db.Queries, participationID, phaseID uuid.UUID, completed bool, completedAt time.Time, actions ...string) {
	ctx := t.Context()
	require.NoError(t, queries.CreateOrUpdateAssessmentCompletion(ctx, db.CreateOrUpdateAssessmentCompletionParams{
		CourseParticipationID: participationID,
		CoursePhaseID:         phaseID,
		CompletedAt:           pgtype.Timestamptz{Time: completedAt, Valid: true},
		Author:                "Seeded Tutor",
		GradeSuggestion:       pgtype.Numeric{Int: big.NewInt(20), Exp: -1, Valid: true},
		Completed:             completed,
	}))
	for _, action := range actions {
		require.NoError(t, queries.CreateActionItem(ctx, db.CreateActionItemParams{
			ID:                    uuid.New(),
			CoursePhaseID:         phaseID,
			CourseParticipationID: participationID,
			Action:                action,
			Author:                "Seeded Tutor",
		}))
	}
}

func actionsOf(previous actionItemDTO.PreviousAssessment) []string {
	actions := make([]string, 0, len(previous.ActionItems))
	for _, item := range previous.ActionItems {
		actions = append(actions, item.Action)
	}
	return actions
}

func (suite *ActionItemServiceTestSuite) TestGetPreviousAssessmentPicksNearestEarlierFinalizedPhase() {
	t := suite.T()
	participationID := uuid.New()
	intro, midterm, current, later := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	startFakeCore(t, intro, midterm, current, later)

	introCompletedAt := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	midtermCompletedAt := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	queries := suite.actionItemService.queries
	seedAssessment(t, queries, participationID, intro, true, introCompletedAt, "Intro action")
	seedAssessment(t, queries, participationID, midterm, true, midtermCompletedAt, "Midterm action 1", "Midterm action 2")
	seedAssessment(t, queries, participationID, current, false, time.Now(), "Current action")
	seedAssessment(t, queries, participationID, later, true, time.Now(), "Later action")
	seedAssessment(t, queries, uuid.New(), midterm, true, midtermCompletedAt, "Other student's action")

	previous, found, err := suite.actionItemService.GetPreviousAssessment(suite.suiteCtx, "", participationID, current)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, midterm, previous.CoursePhaseID)
	assert.True(t, midtermCompletedAt.Equal(previous.CompletedAt.Time))
	assert.ElementsMatch(t, []string{"Midterm action 1", "Midterm action 2"}, actionsOf(previous))
}

func (suite *ActionItemServiceTestSuite) TestGetPreviousAssessmentSkipsAssessmentsThatAreNotFinal() {
	t := suite.T()
	participationID := uuid.New()
	intro, midterm, current := uuid.New(), uuid.New(), uuid.New()
	startFakeCore(t, intro, midterm, current)

	queries := suite.actionItemService.queries
	seedAssessment(t, queries, participationID, intro, true, time.Now(), "Intro action")
	seedAssessment(t, queries, participationID, midterm, false, time.Now(), "Draft midterm action")

	previous, found, err := suite.actionItemService.GetPreviousAssessment(suite.suiteCtx, "", participationID, current)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, intro, previous.CoursePhaseID)
	assert.Equal(t, []string{"Intro action"}, actionsOf(previous))
}

func (suite *ActionItemServiceTestSuite) TestGetPreviousAssessmentWithoutActionItems() {
	t := suite.T()
	participationID := uuid.New()
	midterm, current := uuid.New(), uuid.New()
	startFakeCore(t, midterm, current)
	seedAssessment(t, suite.actionItemService.queries, participationID, midterm, true, time.Now())

	previous, found, err := suite.actionItemService.GetPreviousAssessment(suite.suiteCtx, "", participationID, current)

	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, midterm, previous.CoursePhaseID)
	assert.NotNil(t, previous.ActionItems)
	assert.Empty(t, previous.ActionItems)
}

func (suite *ActionItemServiceTestSuite) TestGetPreviousAssessmentWhenThereIsNone() {
	t := suite.T()
	participationID := uuid.New()
	first, second, offGraph := uuid.New(), uuid.New(), uuid.New()
	startFakeCore(t, first, second)

	queries := suite.actionItemService.queries
	seedAssessment(t, queries, participationID, second, true, time.Now(), "Later action")
	seedAssessment(t, queries, participationID, offGraph, true, time.Now(), "Off-graph action")

	for name, phaseID := range map[string]uuid.UUID{"first phase": first, "no earlier assessment": second, "phase outside the graph": offGraph} {
		_, found, err := suite.actionItemService.GetPreviousAssessment(suite.suiteCtx, "", participationID, phaseID)
		assert.NoError(t, err, name)
		assert.False(t, found, name)
	}
}

func (suite *ActionItemServiceTestSuite) TestGetPreviousAssessmentWhenPhaseOrderLookupFails() {
	t := suite.T()
	core := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(core.Close)
	t.Setenv("SERVER_CORE_HOST", core.URL)

	_, found, err := suite.actionItemService.GetPreviousAssessment(suite.suiteCtx, "", uuid.New(), uuid.New())

	assert.ErrorIs(t, err, ErrPhaseOrderLookup)
	assert.False(t, found)
}

func (suite *ActionItemRouterTestSuite) getPreviousAssessment(phaseID, participationID string) *httptest.ResponseRecorder {
	req, _ := http.NewRequest("GET", "/api/course_phase/"+phaseID+"/student-assessment/action-item/course-participation/"+participationID+"/previous", nil)
	resp := httptest.NewRecorder()
	suite.router.ServeHTTP(resp, req)
	return resp
}

func (suite *ActionItemRouterTestSuite) TestGetPreviousAssessmentActionItems() {
	t := suite.T()
	participationID := uuid.New()
	midterm, current := uuid.New(), uuid.New()
	startFakeCore(t, midterm, current)
	seedAssessment(t, suite.service.queries, participationID, midterm, true, time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC), "Midterm action")

	resp := suite.getPreviousAssessment(current.String(), participationID.String())

	require.Equal(t, http.StatusOK, resp.Code)
	var body struct {
		CoursePhaseID uuid.UUID `json:"coursePhaseID"`
		CompletedAt   time.Time `json:"completedAt"`
		ActionItems   []struct {
			Action string `json:"action"`
		} `json:"actionItems"`
	}
	require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
	assert.Equal(t, midterm, body.CoursePhaseID)
	assert.True(t, time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC).Equal(body.CompletedAt))
	require.Len(t, body.ActionItems, 1)
	assert.Equal(t, "Midterm action", body.ActionItems[0].Action)
}

func (suite *ActionItemRouterTestSuite) TestGetPreviousAssessmentActionItemsWithoutPreviousAssessment() {
	current := uuid.New()
	startFakeCore(suite.T(), current)

	resp := suite.getPreviousAssessment(current.String(), uuid.NewString())

	assert.Equal(suite.T(), http.StatusNoContent, resp.Code)
}

func (suite *ActionItemRouterTestSuite) TestGetPreviousAssessmentActionItemsWhenPhaseOrderLookupFails() {
	core := httptest.NewServer(http.NotFoundHandler())
	suite.T().Cleanup(core.Close)
	suite.T().Setenv("SERVER_CORE_HOST", core.URL)

	resp := suite.getPreviousAssessment(uuid.NewString(), uuid.NewString())

	assert.Equal(suite.T(), http.StatusBadGateway, resp.Code)
}

func (suite *ActionItemRouterTestSuite) TestGetPreviousAssessmentActionItemsInvalidIDs() {
	assert.Equal(suite.T(), http.StatusBadRequest, suite.getPreviousAssessment("invalid", uuid.NewString()).Code)
	assert.Equal(suite.T(), http.StatusBadRequest, suite.getPreviousAssessment(uuid.NewString(), "invalid").Code)
}
