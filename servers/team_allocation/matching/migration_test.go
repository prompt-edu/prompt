package matching

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const nativeMatchingMigration = "0012_native_matching.up.sql"

type migratedPlacement struct {
	team   uuid.UUID
	locked bool
}

// TestNativeMatchingMigration seeds the pre-0012 state of four phases and checks what the migration
// makes of them:
//   - A: allocations newer than its TEASE draft, so the draft starts from the allocations.
//   - B: a TEASE draft newer than the allocations, with locks.
//   - C: only a TEASE draft, with entries that cannot be used.
//   - D: allocations and a TEASE draft that is not an array.
func TestNativeMatchingMigration(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDB(ctx, "../db/migration/0001_schema.up.sql", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	require.NoError(t, err)
	defer cleanup()

	paths, err := filepath.Glob("../db/migration/*.up.sql")
	require.NoError(t, err)
	sort.Strings(paths)
	for _, path := range paths[1:] {
		if filepath.Base(path) >= nativeMatchingMigration {
			break
		}
		applySQLFile(t, ctx, testDB.Conn, path)
	}

	phaseA, phaseB, phaseC, phaseD := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	a1, a2, b1, b2, c1, d1 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	s := make([]uuid.UUID, 8)
	for i := range s {
		s[i] = uuid.New()
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := testDB.Conn.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	for _, team := range []struct {
		id, phase uuid.UUID
		name      string
	}{{a1, phaseA, "A1"}, {a2, phaseA, "A2"}, {b1, phaseB, "B1"}, {b2, phaseB, "B2"}, {c1, phaseC, "C1"}, {d1, phaseD, "D1"}} {
		exec(`INSERT INTO team (id, name, course_phase_id) VALUES ($1, $2, $3)`, team.id, team.name, team.phase)
	}
	allocate := func(student, team, phase uuid.UUID, updatedAt string) {
		exec(`INSERT INTO allocations (id, course_participation_id, team_id, course_phase_id, updated_at, student_first_name, student_last_name)
			VALUES ($1, $2, $3, $4, $5, 'First', 'Last')`, uuid.New(), student, team, phase, updatedAt)
	}
	allocate(s[0], a1, phaseA, "2026-03-01 10:00:00")
	allocate(s[1], a2, phaseA, "2026-03-01 10:00:00")
	allocate(s[2], b1, phaseB, "2026-02-01 10:00:00")
	allocate(s[3], b2, phaseB, "2026-02-01 10:00:00")
	allocate(s[6], d1, phaseD, "2026-02-01 10:00:00")

	tease := func(phase uuid.UUID, draft, locks, savedAt string) {
		exec(`INSERT INTO tease_workspace (course_phase_id, allocations_draft, locked_students, last_saved_at) VALUES ($1, $2::jsonb, $3::jsonb, $4)`,
			phase, draft, locks, savedAt)
	}
	tease(phaseA, `[{"projectId":"`+a2.String()+`","students":["`+s[0].String()+`"]}]`,
		`[["`+s[0].String()+`","`+a1.String()+`"]]`, "2026-02-01 10:00:00+00")
	upper := func(id uuid.UUID) string { return strings.ToUpper(id.String()) }
	// TEASE may send ids in upper case: s3 is listed twice and its lock is upper case.
	tease(phaseB, `[{"projectId":"`+b1.String()+`","students":["`+s[2].String()+`","`+s[3].String()+`","`+upper(s[3])+`"]},{"projectId":"`+b2.String()+`","students":[]}]`,
		`[["`+upper(s[3])+`","`+upper(b1)+`"],["`+s[2].String()+`","`+b2.String()+`"]]`, "2026-03-01 10:00:00+00")
	tease(phaseC, `[{"projectId":"`+c1.String()+`","students":["`+s[4].String()+`","not-a-uuid",42]},"garbage",{"projectId":"`+uuid.NewString()+`","students":["`+s[5].String()+`"]}]`,
		`"no locks"`, "2026-03-01 10:00:00+00")
	tease(phaseD, `{"broken":true}`, `[["`+s[6].String()+`"]]`, "2026-03-01 10:00:00+00")

	applySQLFile(t, ctx, testDB.Conn, filepath.Join("../db/migration", nativeMatchingMigration))

	draft := func(phase uuid.UUID) map[uuid.UUID]migratedPlacement {
		rows, err := testDB.Queries.GetMatchingDraft(ctx, phase)
		require.NoError(t, err)
		result := make(map[uuid.UUID]migratedPlacement, len(rows))
		for _, row := range rows {
			assert.Equal(t, "migration", row.ChangeSource.String)
			assert.False(t, row.ChangedBy.Valid)
			assert.Zero(t, row.ChangedVersion)
			result[row.CourseParticipationID] = migratedPlacement{team: uuid.UUID(row.TeamID.Bytes), locked: row.Locked}
		}
		return result
	}
	saved := func(phase uuid.UUID) map[uuid.UUID]uuid.UUID {
		rows, err := testDB.Queries.GetAllocationsByCoursePhase(ctx, phase)
		require.NoError(t, err)
		result := make(map[uuid.UUID]uuid.UUID, len(rows))
		for _, row := range rows {
			result[row.CourseParticipationID] = row.TeamID
		}
		return result
	}
	published := func(phase uuid.UUID) map[uuid.UUID]uuid.UUID {
		rows, err := testDB.Queries.GetPublishedPlacements(ctx, phase)
		require.NoError(t, err)
		result := make(map[uuid.UUID]uuid.UUID, len(rows))
		for _, row := range rows {
			assert.Equal(t, "First", row.StudentFirstName)
			result[row.CourseParticipationID] = uuid.UUID(row.TeamID.Bytes)
		}
		return result
	}
	workspace := func(phase uuid.UUID) db.MatchingWorkspace {
		row, err := testDB.Queries.GetMatchingWorkspace(ctx, phase)
		require.NoError(t, err)
		return row
	}

	// A: the older TEASE draft is dropped, its lock holds because the allocation agrees with it.
	assert.Equal(t, map[uuid.UUID]migratedPlacement{s[0]: {team: a1, locked: true}, s[1]: {team: a2}}, draft(phaseA))
	assert.Equal(t, map[uuid.UUID]uuid.UUID{s[0]: a1, s[1]: a2}, saved(phaseA))
	assert.Equal(t, saved(phaseA), published(phaseA))
	wsA := workspace(phaseA)
	assert.EqualValues(t, 1, wsA.Version)
	assert.EqualValues(t, 1, wsA.SavedVersion.Int64)
	assert.True(t, wsA.Published)

	// B: the newer TEASE draft wins, only the lock that matches the draft carries over.
	assert.Equal(t, map[uuid.UUID]migratedPlacement{s[2]: {team: b1}, s[3]: {team: b1, locked: true}}, draft(phaseB))
	assert.Equal(t, map[uuid.UUID]uuid.UUID{s[2]: b1, s[3]: b2}, saved(phaseB))
	assert.Equal(t, saved(phaseB), published(phaseB))
	wsB := workspace(phaseB)
	assert.EqualValues(t, 2, wsB.Version, "the draft differs from the saved state")
	assert.EqualValues(t, 1, wsB.SavedVersion.Int64)
	assert.True(t, wsB.Published)

	// C: only the usable entry of the TEASE draft is taken, nothing is saved or published.
	assert.Equal(t, map[uuid.UUID]migratedPlacement{s[4]: {team: c1}}, draft(phaseC))
	assert.Empty(t, saved(phaseC))
	assert.Empty(t, published(phaseC))
	wsC := workspace(phaseC)
	assert.EqualValues(t, 1, wsC.Version)
	assert.False(t, wsC.SavedVersion.Valid)
	assert.False(t, wsC.Published)

	// D: the malformed draft is skipped without failing the migration.
	assert.Equal(t, map[uuid.UUID]migratedPlacement{s[6]: {team: d1}}, draft(phaseD))
	assert.Equal(t, saved(phaseD), published(phaseD))
	assert.EqualValues(t, 1, workspace(phaseD).Version)

	// Students saw their allocations before, so they count as told and only a change mails them.
	claims, err := testDB.Queries.GetLastPublishMails(ctx, phaseB)
	require.NoError(t, err)
	told := map[uuid.UUID]string{}
	for _, claim := range claims {
		told[claim.CourseParticipationID] = claim.Placement
	}
	assert.Equal(t, map[uuid.UUID]string{s[2]: b1.String(), s[3]: b2.String()}, told)
	claims, err = testDB.Queries.GetLastPublishMails(ctx, phaseC)
	require.NoError(t, err)
	assert.Empty(t, claims)

	var waitlisted int
	require.NoError(t, testDB.Conn.QueryRow(ctx, `SELECT COUNT(*) FROM waitlist`).Scan(&waitlisted))
	assert.Zero(t, waitlisted)
}

func applySQLFile(t *testing.T, ctx context.Context, conn *pgxpool.Pool, path string) {
	t.Helper()
	statements, err := os.ReadFile(path)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, string(statements))
	require.NoError(t, err, path)
}
