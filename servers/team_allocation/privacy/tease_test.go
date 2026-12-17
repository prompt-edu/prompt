package privacy

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTeaseDraftEntries(t *testing.T) {
	phaseID, subjectID, otherID := uuid.New(), uuid.New(), uuid.New()
	rows := []db.GetTeaseWorkspacesRow{
		{
			CoursePhaseID:    phaseID,
			AllocationsDraft: []byte(`[{"projectId": "apollo", "students": ["` + strings.ToUpper(subjectID.String()) + `", "` + otherID.String() + `"]}, {"projectId": "gemini", "students": ["` + subjectID.String() + `"]}]`),
			LockedStudents:   []byte(`[["` + subjectID.String() + `", "apollo"], ["` + otherID.String() + `", "gemini"]]`),
		},
		{CoursePhaseID: uuid.New(), AllocationsDraft: []byte(`{"not": "a list"}`), LockedStudents: []byte(`[]`)},
	}

	assert.Equal(t, []teaseDraftEntry{
		{CoursePhaseID: phaseID, ProjectID: "apollo", CourseParticipationID: subjectID.String(), Locked: true},
		{CoursePhaseID: phaseID, ProjectID: "gemini", CourseParticipationID: subjectID.String(), Locked: false},
	}, teaseDraftEntries(rows, []uuid.UUID{subjectID}))
	assert.Empty(t, teaseDraftEntries(rows, []uuid.UUID{uuid.New()}))
}

func TestWithoutTeaseStudents(t *testing.T) {
	subjectID, otherID := uuid.New(), uuid.New()

	t.Run("removes the student and keeps the rest", func(t *testing.T) {
		row := db.GetTeaseWorkspacesRow{
			CoursePhaseID:    uuid.New(),
			AllocationsDraft: []byte(`[{"projectId": "apollo", "students": ["` + strings.ToUpper(subjectID.String()) + `", "` + otherID.String() + `"], "note": 1}]`),
			LockedStudents:   []byte(`[["` + subjectID.String() + `", "apollo"], ["` + otherID.String() + `", "apollo"], "odd"]`),
		}
		params, changed, err := withoutTeaseStudents(row, []uuid.UUID{subjectID})
		require.NoError(t, err)
		assert.True(t, changed)
		assert.Equal(t, row.CoursePhaseID, params.CoursePhaseID)
		assert.JSONEq(t, `[{"projectId": "apollo", "students": ["`+otherID.String()+`"], "note": 1}]`, string(params.AllocationsDraft))
		assert.JSONEq(t, `[["`+otherID.String()+`", "apollo"], "odd"]`, string(params.LockedStudents))
	})

	t.Run("reports no change for other students", func(t *testing.T) {
		row := db.GetTeaseWorkspacesRow{
			AllocationsDraft: []byte(`[{"projectId": "apollo", "students": ["` + otherID.String() + `"]}]`),
			LockedStudents:   []byte(`[]`),
		}
		params, changed, err := withoutTeaseStudents(row, []uuid.UUID{subjectID})
		require.NoError(t, err)
		assert.False(t, changed)
		assert.Equal(t, row.AllocationsDraft, params.AllocationsDraft)
	})

	t.Run("leaves malformed JSON alone", func(t *testing.T) {
		row := db.GetTeaseWorkspacesRow{AllocationsDraft: []byte(`"broken"`), LockedStudents: []byte(`{}`)}
		params, changed, err := withoutTeaseStudents(row, []uuid.UUID{subjectID})
		require.NoError(t, err)
		assert.False(t, changed)
		assert.Equal(t, row.AllocationsDraft, params.AllocationsDraft)
		assert.Equal(t, row.LockedStudents, params.LockedStudents)
	})
}
