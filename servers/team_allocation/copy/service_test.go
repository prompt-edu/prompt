package copy

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyPhaseCopiesTheMatchingSetup(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries { return db.New(conn) })
	require.NoError(t, err)
	defer cleanup()
	queries := testDB.Queries

	source, target := uuid.New(), uuid.New()
	apollo, hermes := uuid.New(), uuid.New()
	skillID := uuid.New()
	require.NoError(t, queries.CreateSkill(ctx, db.CreateSkillParams{ID: skillID, Name: "Swift", CoursePhaseID: source}))
	skillKey := "skill:" + skillID.String()
	_, err = testDB.Conn.Exec(ctx, `INSERT INTO matching_config (course_phase_id, preference_mode, top_k, lot_seed, card_attributes)
		VALUES ($1, 'top_k', 2, 42, ARRAY['gender', $2])`, source, skillKey)
	require.NoError(t, err)
	require.NoError(t, queries.CreateTeam(ctx, db.CreateTeamParams{
		ID: apollo, Name: "Apollo", CoursePhaseID: source,
		MinSize: pgtype.Int4{Int32: 2, Valid: true}, MaxSize: pgtype.Int4{Int32: 4, Valid: true},
	}))
	require.NoError(t, queries.CreateTeam(ctx, db.CreateTeamParams{ID: hermes, Name: "Hermes", CoursePhaseID: source}))
	constraint := func(teamIDs []uuid.UUID, key, origin string) {
		_, err := queries.CreateMatchingConstraint(ctx, db.CreateMatchingConstraintParams{
			ID: uuid.New(), CoursePhaseID: source, TeamIds: teamIDs, AttributeKey: key, Operator: "eq",
			AttributeValue: "x", MinCount: pgtype.Int4{Int32: 1, Valid: true}, Hard: true, Weight: 10, Origin: origin, Active: true,
		})
		require.NoError(t, err)
	}
	constraint([]uuid.UUID{apollo}, "device", "project")
	constraint([]uuid.UUID{}, "gender", "project")
	constraint([]uuid.UUID{hermes}, skillKey, "project")
	constraint([]uuid.UUID{hermes}, "nationality", "matching")

	require.NoError(t, NewCopyService(*queries, testDB.Conn).CopyPhase(ctx, source, target))

	config, err := queries.GetMatchingConfig(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, "top_k", config.PreferenceMode)
	assert.EqualValues(t, 2, config.TopK)
	assert.NotEqual(t, int64(42), config.LotSeed, "the copy draws its own lot")
	skills, err := queries.GetSkillsByCoursePhase(ctx, target)
	require.NoError(t, err)
	require.Len(t, skills, 1)
	copiedSkillKey := "skill:" + skills[0].ID.String()
	assert.Equal(t, []string{"gender", copiedSkillKey}, config.CardAttributes, "skill keys point at the copied skill")

	teams, err := queries.GetTeamsByCoursePhase(ctx, target)
	require.NoError(t, err)
	require.Len(t, teams, 2)
	byName := map[string]db.Team{}
	for _, team := range teams {
		byName[team.Name] = team
	}
	assert.NotEqual(t, apollo, byName["Apollo"].ID)
	assert.EqualValues(t, 2, byName["Apollo"].MinSize.Int32)
	assert.EqualValues(t, 4, byName["Apollo"].MaxSize.Int32)
	assert.False(t, byName["Hermes"].MinSize.Valid)

	copied, err := queries.ListMatchingConstraints(ctx, target)
	require.NoError(t, err)
	byKey := map[string][]uuid.UUID{}
	for _, c := range copied {
		assert.Equal(t, "project", c.Origin)
		byKey[c.AttributeKey] = c.TeamIds
	}
	assert.Equal(t, map[string][]uuid.UUID{"device": {byName["Apollo"].ID}, "gender": {}, copiedSkillKey: {byName["Hermes"].ID}}, byKey,
		"project constraints point at the copied teams, the one added while matching stays behind")
}
