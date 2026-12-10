package coursePhaseType

import (
	"context"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdkTestUtils "github.com/prompt-edu/prompt-sdk/testutils"
	db "github.com/prompt-edu/prompt/servers/core/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPresentationPhaseTypeExists(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries {
		return db.New(conn)
	}, "../database_dumps/copy_course_test.sql")
	require.NoError(t, err)
	defer cleanup()

	service := NewCoursePhaseTypeService(*testDB.Queries, testDB.Conn, false)

	require.NoError(t, service.initPresentation())
	require.NoError(t, service.initPresentation(), "initialization must be idempotent")

	exists, err := testDB.Queries.TestPresentationPhaseTypeExists(ctx)
	require.NoError(t, err)
	assert.True(t, exists)

	phaseTypes, err := testDB.Queries.GetAllCoursePhaseTypes(ctx)
	require.NoError(t, err)

	presentationCount := 0
	for _, phaseType := range phaseTypes {
		if phaseType.Name != "Presentation" {
			continue
		}
		presentationCount++
		assert.Equal(t, "{CORE_HOST}/presentation/api", phaseType.BaseUrl)

		phaseInputs, err := testDB.Queries.GetCoursePhaseRequiredPhaseInputs(ctx, phaseType.ID)
		require.NoError(t, err)
		require.Len(t, phaseInputs, 1)
		assert.Equal(t, "teams", phaseInputs[0].DtoName)
		assert.True(t, phaseInputs[0].Optional)

		participationInputs, err := testDB.Queries.GetCoursePhaseRequiredParticipationInputs(ctx, phaseType.ID)
		require.NoError(t, err)
		require.Len(t, participationInputs, 1)
		assert.Equal(t, "teamAllocation", participationInputs[0].DtoName)
		assert.True(t, participationInputs[0].Optional)
	}
	assert.Equal(t, 1, presentationCount)

	presentationDTOs, err := service.GetAllCoursePhaseTypes(ctx)
	require.NoError(t, err)
	for _, phaseType := range presentationDTOs {
		if phaseType.Name == "Presentation" {
			require.Len(t, phaseType.RequiredPhaseInputDTOs, 1)
			assert.True(t, phaseType.RequiredPhaseInputDTOs[0].Optional)
			require.Len(t, phaseType.RequiredParticipationInputDTOs, 1)
			assert.True(t, phaseType.RequiredParticipationInputDTOs[0].Optional)
			return
		}
	}
	t.Fatal("Presentation phase type DTO not found")
}

func TestPresentationPhaseTypeInitializationRestoresMissingInputs(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries {
		return db.New(conn)
	}, "../database_dumps/copy_course_test.sql")
	require.NoError(t, err)
	defer cleanup()

	service := NewCoursePhaseTypeService(*testDB.Queries, testDB.Conn, false)

	presentationPhaseID := uuid.MustParse("12345678-1234-1234-1234-123456789012")
	require.NoError(t, testDB.Queries.CreateCoursePhaseType(ctx, db.CreateCoursePhaseTypeParams{
		ID:           presentationPhaseID,
		Name:         "Presentation",
		InitialPhase: false,
		BaseUrl:      "{CORE_HOST}/presentation/api",
		Description:  pgtype.Text{String: "Existing Presentation phase type without input descriptors.", Valid: true},
	}))

	require.NoError(t, service.initPresentation())
	require.NoError(t, service.initPresentation(), "restored input descriptors must remain idempotent")

	phaseInputs, err := testDB.Queries.GetCoursePhaseRequiredPhaseInputs(ctx, presentationPhaseID)
	require.NoError(t, err)
	require.Len(t, phaseInputs, 1)
	assert.Equal(t, "teams", phaseInputs[0].DtoName)
	assert.True(t, phaseInputs[0].Optional)

	participationInputs, err := testDB.Queries.GetCoursePhaseRequiredParticipationInputs(ctx, presentationPhaseID)
	require.NoError(t, err)
	require.Len(t, participationInputs, 1)
	assert.Equal(t, "teamAllocation", participationInputs[0].DtoName)
	assert.True(t, participationInputs[0].Optional)
}

func TestInfrastructureSetupPhaseTypeExists(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries {
		return db.New(conn)
	}, "../database_dumps/copy_course_test.sql")
	require.NoError(t, err)
	defer cleanup()

	service := NewCoursePhaseTypeService(*testDB.Queries, testDB.Conn, false)

	require.NoError(t, service.initInfrastructureSetup())
	require.NoError(t, service.initInfrastructureSetup(), "initialization must be idempotent")

	exists, err := testDB.Queries.TestInfrastructureSetupTypeExists(ctx)
	require.NoError(t, err)
	assert.True(t, exists)

	phaseTypes, err := testDB.Queries.GetAllCoursePhaseTypes(ctx)
	require.NoError(t, err)

	infrastructureSetupCount := 0
	for _, phaseType := range phaseTypes {
		if phaseType.Name != "Infrastructure Setup" {
			continue
		}
		infrastructureSetupCount++
		assert.Equal(t, "{CORE_HOST}/infrastructure-setup/api", phaseType.BaseUrl)

		phaseInputs, err := testDB.Queries.GetCoursePhaseRequiredPhaseInputs(ctx, phaseType.ID)
		require.NoError(t, err)
		require.Len(t, phaseInputs, 1)
		assert.Equal(t, "teams", phaseInputs[0].DtoName)
		assert.False(t, phaseInputs[0].Optional)

		participationInputs, err := testDB.Queries.GetCoursePhaseRequiredParticipationInputs(ctx, phaseType.ID)
		require.NoError(t, err)
		require.Len(t, participationInputs, 1)
		assert.Equal(t, "teamAllocation", participationInputs[0].DtoName)
		assert.False(t, participationInputs[0].Optional)
	}
	assert.Equal(t, 1, infrastructureSetupCount)
}

func TestDevServiceURLFollowsTheStackPortOffset(t *testing.T) {
	t.Setenv("PROMPT_PORT_OFFSET", "")
	assert.Equal(t, "http://localhost:8085/assessment/api", devServiceURL(8085, "/assessment/api"))

	t.Setenv("PROMPT_PORT_OFFSET", "200")
	assert.Equal(t, "http://localhost:8285/assessment/api", devServiceURL(8085, "/assessment/api"))

	t.Setenv("PROMPT_PORT_OFFSET", "not-a-number")
	assert.Equal(t, "http://localhost:8085/assessment/api", devServiceURL(8085, "/assessment/api"))
}

type requiredInput struct {
	Optional      bool
	Specification string
}

func requiredParticipationInputs(t *testing.T, queries *db.Queries, phaseTypeName string) map[string]requiredInput {
	ctx := context.Background()
	phaseType, err := queries.GetCoursePhaseTypeByName(ctx, phaseTypeName)
	require.NoError(t, err)
	inputs, err := queries.GetCoursePhaseRequiredParticipationInputs(ctx, phaseType.ID)
	require.NoError(t, err)
	byName := map[string]requiredInput{}
	for _, input := range inputs {
		byName[input.DtoName] = requiredInput{Optional: input.Optional, Specification: string(input.Specification)}
	}
	return byName
}

func TestOnlyTeamAllocationInputsAreOptional(t *testing.T) {
	ctx := context.Background()
	// no seed, so both phase types are created from scratch
	testDB, cleanup, err := sdkTestUtils.SetupTestDBWithMigrations(ctx, "../db/migration", func(conn *pgxpool.Pool) *db.Queries {
		return db.New(conn)
	})
	require.NoError(t, err)
	defer cleanup()

	service := NewCoursePhaseTypeService(*testDB.Queries, testDB.Conn, false)
	require.NoError(t, service.initTeamAllocation())
	require.NoError(t, service.initInterview())

	freshTeamAllocation := requiredParticipationInputs(t, testDB.Queries, "Team Allocation")
	require.ElementsMatch(t, []string{"applicationAnswers", "devices", "scoreLevel", "score"}, slices.Collect(maps.Keys(freshTeamAllocation)))
	for name, input := range freshTeamAllocation {
		assert.True(t, input.Optional, name)
	}
	assert.JSONEq(t, `{"type": "integer"}`, freshTeamAllocation["score"].Specification)

	interview := requiredParticipationInputs(t, testDB.Queries, "Interview")
	require.ElementsMatch(t, []string{"applicationAnswers", "score"}, slices.Collect(maps.Keys(interview)))
	for name, input := range interview {
		assert.False(t, input.Optional, name)
	}

	// put Team Allocation back to what the init created before migration 0037
	phaseType, err := testDB.Queries.GetCoursePhaseTypeByName(ctx, "Team Allocation")
	require.NoError(t, err)
	_, err = testDB.Conn.Exec(ctx, "UPDATE course_phase_type_participation_required_input_dto SET optional = false WHERE course_phase_type_id = $1", phaseType.ID)
	require.NoError(t, err)
	_, err = testDB.Conn.Exec(ctx, "DELETE FROM course_phase_type_participation_required_input_dto WHERE course_phase_type_id = $1 AND dto_name = 'score'", phaseType.ID)
	require.NoError(t, err)

	migration, err := os.ReadFile("../db/migration/0037_team_allocation_optional_inputs.up.sql")
	require.NoError(t, err)
	_, err = testDB.Conn.Exec(ctx, string(migration))
	require.NoError(t, err)

	assert.Equal(t, freshTeamAllocation, requiredParticipationInputs(t, testDB.Queries, "Team Allocation"), "an existing database must end up like a fresh one")
	assert.Equal(t, interview, requiredParticipationInputs(t, testDB.Queries, "Interview"))
}
