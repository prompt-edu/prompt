package teams

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"
	promptSDK "github.com/prompt-edu/prompt-sdk"
	db "github.com/prompt-edu/prompt/servers/team_allocation/db/sqlc"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/engine"
	"github.com/prompt-edu/prompt/servers/team_allocation/matching/matchingDTO"
	"github.com/prompt-edu/prompt/servers/team_allocation/team/teamDTO"
)

// Soft constraints from a CSV get the same default weight as the database column.
const importedConstraintWeight = 10

var importOperators = []struct {
	symbol   string
	operator engine.Operator
}{
	// Two-character operators first, so "!=" is not read as "!" followed by "=".
	{"!=", engine.OpNeq}, {">=", engine.OpGte}, {"<=", engine.OpLte}, {"=", engine.OpEq},
}

type importColumn struct {
	key      string
	operator string
	value    string
	hard     bool
}

type importRow struct {
	name        string
	minSize     *int
	maxSize     *int
	constraints []matchingDTO.ConstraintInput
	// headers names the CSV column of each constraint, for error messages.
	headers []string
}

// ImportTeams creates or updates teams from a CSV with the header name,minSize,maxSize followed by
// optional constraint columns. It writes nothing when any row has an error, or on a dry run.
func (s *TeamsService) ImportTeams(ctx context.Context, authHeader string, coursePhaseID uuid.UUID, content string, dryRun bool) (teamDTO.TeamImportResult, error) {
	result := teamDTO.TeamImportResult{Errors: []teamDTO.TeamImportError{}}
	addError := func(line int, format string, args ...any) {
		result.Errors = append(result.Errors, teamDTO.TeamImportError{Line: line, Message: fmt.Sprintf(format, args...)})
	}

	records, err := readCSV(content)
	if err != nil {
		addError(1, "%v", err)
		return result, nil
	}
	if len(records) == 0 {
		addError(1, "the CSV is empty")
		return result, nil
	}
	columns, headerErrors, err := parseImportHeader(records[0], s.matching.AttributeKeyValidator(ctx, authHeader, coursePhaseID))
	if err != nil {
		return result, err
	}
	for _, message := range headerErrors {
		addError(1, "%s", message)
	}
	if len(headerErrors) > 0 {
		return result, nil
	}

	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer promptSDK.DeferDBRollback(tx, ctx)
	qtx := s.queries.WithTx(tx)

	existing, err := qtx.GetTeamsByCoursePhaseForUpdate(ctx, coursePhaseID)
	if err != nil {
		return result, fmt.Errorf("could not load the teams: %w", err)
	}
	teamsByName := make(map[string]db.Team, len(existing))
	for _, team := range existing {
		teamsByName[strings.ToLower(strings.TrimSpace(team.Name))] = team
	}

	rows := make([]importRow, 0, len(records)-1)
	teamIDs := make(map[string]uuid.UUID)
	for index, record := range records[1:] {
		line := index + 2
		if isBlank(record) {
			continue
		}
		row, err := parseImportRow(record, records[0], columns)
		if err != nil {
			addError(line, "%v", err)
			continue
		}
		key := strings.ToLower(row.name)
		if _, seen := teamIDs[key]; seen {
			addError(line, "team %q is listed more than once", row.name)
			continue
		}
		if team, ok := teamsByName[key]; ok {
			teamIDs[key] = team.ID
		} else {
			teamIDs[key] = uuid.New()
		}
		teamID := teamIDs[key]
		phaseTeams := map[uuid.UUID]bool{teamID: true}
		noKeyCheck := func(string) error { return nil }
		for i, input := range row.constraints {
			input.TeamIDs = []uuid.UUID{teamID}
			validated, err := matching.ValidateConstraintInput(input, phaseTeams, noKeyCheck)
			if err != nil {
				addError(line, "column %s: %s", row.headers[i], strings.TrimPrefix(err.Error(), matching.ErrInvalidInput.Error()+": "))
				continue
			}
			row.constraints[i] = validated
		}
		rows = append(rows, row)
	}
	if len(result.Errors) > 0 {
		return result, nil
	}

	for _, row := range rows {
		teamID := teamIDs[strings.ToLower(row.name)]
		if _, ok := teamsByName[strings.ToLower(row.name)]; ok {
			result.Updated++
		} else {
			result.Created++
		}
		result.Constraints += len(row.constraints)
		if dryRun {
			continue
		}
		if err := s.writeImportRow(ctx, qtx, coursePhaseID, teamID, row, teamsByName); err != nil {
			return teamDTO.TeamImportResult{}, err
		}
	}
	if dryRun {
		return result, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return teamDTO.TeamImportResult{}, fmt.Errorf("failed to commit transaction: %w", err)
	}
	return result, s.matching.TeamsChanged(ctx, coursePhaseID, len(rows) > 0)
}

func (s *TeamsService) writeImportRow(ctx context.Context, qtx *db.Queries, coursePhaseID, teamID uuid.UUID, row importRow, teamsByName map[string]db.Team) error {
	if _, ok := teamsByName[strings.ToLower(row.name)]; ok {
		if err := qtx.UpdateTeam(ctx, db.UpdateTeamParams{
			ID: teamID, CoursePhaseID: coursePhaseID, Name: row.name, MinSize: matching.Int4(row.minSize), MaxSize: matching.Int4(row.maxSize),
		}); err != nil {
			return fmt.Errorf("could not update team %q: %w", row.name, err)
		}
		if _, err := qtx.DeleteSingleTeamProjectConstraints(ctx, db.DeleteSingleTeamProjectConstraintsParams{
			CoursePhaseID: coursePhaseID, TeamID: teamID,
		}); err != nil {
			return fmt.Errorf("could not replace the constraints of team %q: %w", row.name, err)
		}
	} else if err := qtx.CreateTeam(ctx, db.CreateTeamParams{
		ID: teamID, Name: row.name, CoursePhaseID: coursePhaseID, MinSize: matching.Int4(row.minSize), MaxSize: matching.Int4(row.maxSize),
	}); err != nil {
		return fmt.Errorf("could not create team %q: %w", row.name, err)
	}
	for _, input := range row.constraints {
		if _, err := qtx.CreateMatchingConstraint(ctx, db.CreateMatchingConstraintParams{
			ID:             uuid.New(),
			CoursePhaseID:  coursePhaseID,
			TeamIds:        input.TeamIDs,
			AttributeKey:   input.AttributeKey,
			Operator:       input.Operator,
			AttributeValue: input.Value,
			MinCount:       matching.Int4(input.Min),
			MaxCount:       matching.Int4(input.Max),
			Hard:           input.Hard,
			Weight:         int32(input.Weight),
			Origin:         input.Origin,
			Active:         input.Active,
		}); err != nil {
			return fmt.Errorf("could not create a constraint of team %q: %w", row.name, err)
		}
	}
	return nil
}

func readCSV(content string) ([][]string, error) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(content, "\ufeff")))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	var records [][]string
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the CSV cannot be read: %w", err)
		}
		records = append(records, record)
	}
}

func isBlank(record []string) bool {
	for _, cell := range record {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// parseImportHeader returns the constraint columns and the problems with the header. The error is
// set only when the attribute keys could not be checked at all.
func parseImportHeader(header []string, checkKey func(string) error) ([]importColumn, []string, error) {
	var problems []string
	expected := []string{"name", "minsize", "maxsize"}
	if len(header) < len(expected) {
		return nil, []string{"the header must start with name,minSize,maxSize"}, nil
	}
	for i, name := range expected {
		if strings.ToLower(strings.TrimSpace(header[i])) != name {
			return nil, []string{"the header must start with name,minSize,maxSize"}, nil
		}
	}
	columns := make([]importColumn, 0, len(header)-len(expected))
	for _, raw := range header[len(expected):] {
		column, err := parseImportColumn(strings.TrimSpace(raw))
		if err == nil {
			err = checkKey(column.key)
			if err != nil && !errors.Is(err, matching.ErrInvalidInput) {
				return nil, nil, err
			}
		}
		if err != nil {
			message := strings.TrimPrefix(err.Error(), matching.ErrInvalidInput.Error()+": ")
			problems = append(problems, fmt.Sprintf("column %s: %s", raw, message))
			continue
		}
		columns = append(columns, column)
	}
	return columns, problems, nil
}

// parseImportColumn reads a constraint column header like device=MacBook, ~nationality=German or
// skill:<id>>=4. Without an operator the column constrains the key itself, which only teamSize allows.
func parseImportColumn(header string) (importColumn, error) {
	column := importColumn{hard: true}
	if strings.HasPrefix(header, "~") {
		column.hard = false
		header = header[1:]
	}
	for i := range header {
		for _, op := range importOperators {
			if strings.HasPrefix(header[i:], op.symbol) {
				column.key = strings.TrimSpace(header[:i])
				column.operator = string(op.operator)
				column.value = strings.TrimSpace(header[i+len(op.symbol):])
				return column, validateColumnKey(column)
			}
		}
	}
	column.key, column.operator = header, string(engine.OpEq)
	return column, validateColumnKey(column)
}

func validateColumnKey(column importColumn) error {
	if column.key == "" {
		return errors.New("the attribute key is missing")
	}
	return nil
}

func parseImportRow(record []string, header []string, columns []importColumn) (importRow, error) {
	cell := func(i int) string {
		if i < len(record) {
			return strings.TrimSpace(record[i])
		}
		return ""
	}
	if len(record) > 3+len(columns) {
		return importRow{}, fmt.Errorf("the row has %d cells, the header %d", len(record), 3+len(columns))
	}
	row := importRow{name: cell(0)}
	if row.name == "" {
		return importRow{}, errors.New("the team name is missing")
	}
	var err error
	if row.minSize, err = optionalInt(cell(1)); err != nil {
		return importRow{}, fmt.Errorf("minSize: %w", err)
	}
	if row.maxSize, err = optionalInt(cell(2)); err != nil {
		return importRow{}, fmt.Errorf("maxSize: %w", err)
	}
	if err := validateTeamSize(row.minSize, row.maxSize); err != nil {
		return importRow{}, err
	}
	for i, column := range columns {
		value := cell(3 + i)
		if value == "" {
			continue
		}
		minCount, maxCount, err := parseRange(value)
		if err != nil {
			return importRow{}, fmt.Errorf("column %s: %w", header[3+i], err)
		}
		row.headers = append(row.headers, header[3+i])
		row.constraints = append(row.constraints, matchingDTO.ConstraintInput{
			AttributeKey: column.key,
			Operator:     column.operator,
			Value:        column.value,
			Min:          minCount,
			Max:          maxCount,
			Hard:         column.hard,
			Weight:       importedConstraintWeight,
			Origin:       matchingDTO.OriginProject,
			Active:       true,
		})
	}
	return row, nil
}

func optionalInt(value string) (*int, error) {
	if value == "" {
		return nil, nil
	}
	// 32 bits, because the number ends up in an INT column
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("%q is not a whole number", value)
	}
	number := int(parsed)
	return &number, nil
}

// parseRange reads a constraint cell: n (exactly n), a-b, a- (at least a) or -b (at most b).
func parseRange(value string) (*int, *int, error) {
	low, high, isRange := strings.Cut(value, "-")
	if !isRange {
		n, err := optionalInt(value)
		return n, n, err
	}
	minCount, err := optionalInt(strings.TrimSpace(low))
	if err != nil {
		return nil, nil, err
	}
	maxCount, err := optionalInt(strings.TrimSpace(high))
	if err != nil {
		return nil, nil, err
	}
	if minCount == nil && maxCount == nil {
		return nil, nil, fmt.Errorf("%q needs a bound", value)
	}
	return minCount, maxCount, nil
}
