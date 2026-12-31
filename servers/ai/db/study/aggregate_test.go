package study

import (
	"context"
	"encoding/csv"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
)

const scriptPath = "/tmp/aggregate.sql"

// Runs the script with psql, as an admin does, so a migration that breaks it fails here.
func TestAggregate(t *testing.T) {
	ctx := context.Background()
	migrations, err := filepath.Glob("../migration/*.up.sql")
	require.NoError(t, err)
	require.NotEmpty(t, migrations)
	files := []testcontainers.ContainerFile{
		{HostFilePath: "aggregate.sql", ContainerFilePath: scriptPath, FileMode: 0o644},
		{HostFilePath: "testdata/fixture.sql", ContainerFilePath: "/docker-entrypoint-initdb.d/9999_fixture.sql", FileMode: 0o644},
	}
	for _, migration := range migrations {
		files = append(files, testcontainers.ContainerFile{
			HostFilePath:      migration,
			ContainerFilePath: "/docker-entrypoint-initdb.d/" + filepath.Base(migration),
			FileMode:          0o644,
		})
	}
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: "postgres:15",
			Env:   map[string]string{"POSTGRES_USER": "testuser", "POSTGRES_PASSWORD": "testpass", "POSTGRES_DB": "prompt"},
			Files: files,
			WaitingFor: wait.ForAll(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
				wait.ForListeningPort("5432/tcp"),
			),
		},
		Started: true,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	aggregate := func(variables ...string) (string, []map[string]string) {
		command := []string{"psql", "-U", "testuser", "-d", "prompt", "--csv", "-f", scriptPath}
		for _, variable := range variables {
			command = append(command, "-v", variable)
		}
		exitCode, reader, err := container.Exec(ctx, command, exec.Multiplexed())
		require.NoError(t, err)
		output, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.Zero(t, exitCode, string(output))
		records, err := csv.NewReader(strings.NewReader(string(output))).ReadAll()
		require.NoError(t, err)
		rows := make([]map[string]string, 0, len(records)-1)
		for _, record := range records[1:] {
			row := map[string]string{}
			for column, name := range records[0] {
				row[name] = record[column]
			}
			rows = append(rows, row)
		}
		return string(output), rows
	}

	output, rows := aggregate("from=2027-02-01", "to=2027-04-01")
	require.Len(t, rows, 1, "the template version with one tutor and the phase rows are withheld")
	for column, expected := range map[string]string{
		"course_phase": "all", "tutors": "9", "students": "9", "students_with_repeated_calls": "1",
		"calls": "14", "calls_success": "9", "calls_error": "1", "calls_timeout": "1", "calls_cancelled": "1",
		"calls_denied": "1", "calls_pending": "1", "calls_shown": "8", "calls_decided": "7",
		"accepted": "3", "edited": "3", "rejected": "4", "accepted_rate": "0.300", "rejected_rate": "0.400",
		"edit_distance_p50": "40.0", "edit_distance_p90": "128.0", "edited_up_to_10_chars": "1",
		"edited_over_100_chars": "1", "decision_seconds_p50": "27.5", "first_token_ms_p50": "1300",
		"total_ms_p90": "9200", "prompt_tokens_sum": "6300", "completion_tokens_p50": "180",
	} {
		assert.Equal(t, expected, rows[0][column], column)
	}
	for _, identifier := range []string{"tutor-", "admin-", "22222222-"} {
		assert.NotContains(t, output, identifier, "no actor or participation id may leave the database")
	}

	_, rows = aggregate("from=2027-02-01", "min_tutors=4")
	require.Len(t, rows, 3)
	assert.Equal(t, "11111111-0000-0000-0000-000000000001", rows[1]["course_phase"])
	assert.Equal(t, "other", rows[2]["course_phase"], "the three small phases are merged")
	assert.Equal(t, "4", rows[2]["tutors"])

	_, rows = aggregate()
	require.Len(t, rows, 1)
	assert.Equal(t, "15", rows[0]["calls"], "without a period every call counts")
}
