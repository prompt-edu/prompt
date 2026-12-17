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
	// Core gives the questions of the copied application new ids. One question has a counterpart in
	// the copy, one has none, and one is still named by its access key.
	answerKey, copiedAnswerKey, lostAnswerKey := "answer:"+uuid.NewString(), "answer:"+uuid.NewString(), "answer:"+uuid.NewString()
	_, err = testDB.Conn.Exec(ctx, `INSERT INTO matching_config (course_phase_id, preference_mode, top_k, lot_seed, card_attributes)
		VALUES ($1, 'top_k', 2, 42, ARRAY['gender', $2, $3, $4, 'answer:motivation'])`, source, skillKey, answerKey, lostAnswerKey)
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
	constraint([]uuid.UUID{}, skillKey, "project")
	constraint([]uuid.UUID{hermes}, "level", "project")
	constraint([]uuid.UUID{}, "nationality", "matching")
	embargo, err := queries.CreateMatchingValueList(ctx, db.CreateMatchingValueListParams{
		ID: uuid.New(), CoursePhaseID: source, Name: "Embargo", AttributeKey: "nationality", Values: []string{"IR", "KP"},
	})
	require.NoError(t, err)

	require.NoError(t, NewCopyService(*queries, testDB.Conn, nil).CopyPhase(ctx, source, target, map[string]string{answerKey: copiedAnswerKey}))

	config, err := queries.GetMatchingConfig(ctx, target)
	require.NoError(t, err)
	assert.Equal(t, "top_k", config.PreferenceMode)
	assert.EqualValues(t, 2, config.TopK)
	assert.NotEqual(t, int64(42), config.LotSeed, "the copy draws its own lot")
	skills, err := queries.GetSkillsByCoursePhase(ctx, target)
	require.NoError(t, err)
	require.Len(t, skills, 1)
	copiedSkillKey := "skill:" + skills[0].ID.String()
	assert.Equal(t, []string{"gender", copiedSkillKey, copiedAnswerKey, "answer:motivation"}, config.CardAttributes,
		"skill and answer keys point at the copies, the question without a counterpart is gone")

	teams, err := queries.GetTeamsByCoursePhase(ctx, target)
	require.NoError(t, err)
	assert.Empty(t, teams, "teams change with every course, so they stay behind")

	copied, err := queries.ListMatchingConstraints(ctx, target)
	require.NoError(t, err)
	assert.Empty(t, copied, "no rule comes along, not even one for every project")

	lists, err := queries.ListMatchingValueLists(ctx, target)
	require.NoError(t, err)
	require.Len(t, lists, 1)
	assert.NotEqual(t, embargo.ID, lists[0].ID, "the copy gets its own id")
	assert.Equal(t, "Embargo", lists[0].Name)
	assert.Equal(t, "nationality", lists[0].AttributeKey)
	assert.Equal(t, []string{"IR", "KP"}, lists[0].Values)
	sourceLists, err := queries.ListMatchingValueLists(ctx, source)
	require.NoError(t, err)
	assert.Equal(t, []db.MatchingValueList{embargo}, sourceLists, "the source keeps its list")
}
