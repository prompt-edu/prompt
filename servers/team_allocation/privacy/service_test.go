package privacy

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkAuth "github.com/prompt-edu/prompt-sdk/keycloakTokenVerifier"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	"github.com/prompt-edu/prompt-sdk/utils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTutorIDs(t *testing.T) {
	participationA, participationB := uuid.New(), uuid.New()
	studentID, userID := uuid.New(), uuid.New()

	tests := []struct {
		name    string
		subject sdkAuth.SubjectIdentifiers
		want    []uuid.UUID
	}{
		{
			name:    "student with participations",
			subject: sdkAuth.SubjectIdentifiers{CourseParticipationIDs: []uuid.UUID{participationA, participationB}, StudentID: studentID, UserID: userID},
			want:    []uuid.UUID{participationA, participationB, studentID, userID},
		},
		{
			name:    "student without a Keycloak account",
			subject: sdkAuth.SubjectIdentifiers{CourseParticipationIDs: []uuid.UUID{participationA}, StudentID: studentID},
			want:    []uuid.UUID{participationA, studentID},
		},
		{
			name:    "course editor without a student record",
			subject: sdkAuth.SubjectIdentifiers{UserID: userID},
			want:    []uuid.UUID{userID},
		},
		{
			name:    "no identifiers",
			subject: sdkAuth.SubjectIdentifiers{},
			want:    []uuid.UUID{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tutorIDs(tt.subject))
		})
	}
}

// forgottenStudents records the students whose matching runs the deletion dropped.
type forgottenStudents struct{ ids [][]uuid.UUID }

func (f *forgottenStudents) ForgetStudents(ids []uuid.UUID) { f.ids = append(f.ids, ids) }

func TestMatchingRowsAreExportedAndDeleted(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	require.NoError(t, err)
	defer cleanup()

	phaseID, teamID, subjectID, otherID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		_, err := testDB.Conn.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO team (id, name, course_phase_id) VALUES ($1, 'Apollo', $2)`, teamID, phaseID)
	for _, id := range []uuid.UUID{subjectID, otherID} {
		exec(`INSERT INTO matching_draft (course_phase_id, course_participation_id, team_id, change_source, changed_by) VALUES ($1, $2, $3, 'manual', 'Lena Lecturer')`, phaseID, id, teamID)
		exec(`INSERT INTO matching_exclusion (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, phaseID, id, teamID)
		exec(`INSERT INTO waitlist (course_phase_id, course_participation_id, position) VALUES ($1, $2, 1)`, phaseID, id)
		exec(`INSERT INTO published_placement (course_phase_id, course_participation_id, team_id) VALUES ($1, $2, $3)`, phaseID, id, teamID)
		exec(`INSERT INTO publish_mail (course_phase_id, course_participation_id, publish_id, placement) VALUES ($1, $2, $3, 'waitlist')`, phaseID, id, uuid.New())
	}
	// TEASE wrote the ids in whatever case it got them
	exec(`INSERT INTO tease_workspace (course_phase_id, allocations_draft, locked_students) VALUES ($1, $2, $3)`, phaseID,
		`[{"projectId": "`+teamID.String()+`", "students": ["`+strings.ToUpper(subjectID.String())+`", "`+otherID.String()+`"]}]`,
		`[["`+strings.ToUpper(subjectID.String())+`", "`+teamID.String()+`"], ["`+otherID.String()+`", "`+teamID.String()+`"]]`)
	runs := &forgottenStudents{}
	service := NewTeamsPrivacyService(*testDB.Queries, testDB.Conn, runs)
	subject := sdkAuth.SubjectIdentifiers{CourseParticipationIDs: []uuid.UUID{subjectID}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)

	var uploaded []byte
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uploaded, _ = io.ReadAll(r.Body)
	}))
	defer storage.Close()
	export, err := utils.NewExport()
	require.NoError(t, err)
	require.NoError(t, service.DataExportHandler(c, export, subject))
	require.NoError(t, export.Err())
	require.NoError(t, export.UploadTo(ctx, storage.URL))

	archive, err := zip.NewReader(bytes.NewReader(uploaded), int64(len(uploaded)))
	require.NoError(t, err)
	files := map[string]bool{}
	for _, file := range archive.File {
		files[file.Name] = true
	}
	for _, name := range []string{"matching_draft.json", "matching_exclusions.json", "waitlist.json", "published_placement.json", "publish_mail.json", "tease_draft.json"} {
		assert.True(t, files[name], name)
	}
	draftFile, err := archive.Open("matching_draft.json")
	require.NoError(t, err)
	draftExport, err := io.ReadAll(draftFile)
	require.NoError(t, err)
	assert.Contains(t, string(draftExport), subjectID.String())
	assert.NotContains(t, string(draftExport), "Lena Lecturer", "the export must not name the lecturer")
	tease, err := archive.Open("tease_draft.json")
	require.NoError(t, err)
	teaseExport, err := io.ReadAll(tease)
	require.NoError(t, err)
	assert.Contains(t, string(teaseExport), subjectID.String())
	assert.NotContains(t, string(teaseExport), otherID.String())

	require.NoError(t, service.DataDeletionHandler(c, subject))
	assert.Equal(t, [][]uuid.UUID{{subjectID}}, runs.ids, "the matching runs holding the subject are dropped")
	for _, table := range []string{"matching_draft", "matching_exclusion", "waitlist", "published_placement", "publish_mail"} {
		var subjectRows, otherRows int
		require.NoError(t, testDB.Conn.QueryRow(ctx,
			`SELECT COUNT(*) FILTER (WHERE course_participation_id = $1), COUNT(*) FILTER (WHERE course_participation_id = $2) FROM `+table,
			subjectID, otherID).Scan(&subjectRows, &otherRows))
		assert.Zero(t, subjectRows, table)
		assert.Equal(t, 1, otherRows, table)
	}
	var draft, locks string
	require.NoError(t, testDB.Conn.QueryRow(ctx,
		`SELECT allocations_draft::text, locked_students::text FROM tease_workspace WHERE course_phase_id = $1`, phaseID).Scan(&draft, &locks))
	assert.JSONEq(t, `[{"projectId": "`+teamID.String()+`", "students": ["`+otherID.String()+`"]}]`, draft)
	assert.JSONEq(t, `[["`+otherID.String()+`", "`+teamID.String()+`"]]`, locks)
}
